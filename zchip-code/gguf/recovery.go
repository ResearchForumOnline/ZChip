package gguf

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
)

type Report struct {
	Status                                string
	ModelBytes, InputBytes, RecoveryBytes int64
	SHA256                                string // expected digest of the full healthy file
	ActualSHA256                          string // measured digest of the input before any repair
	Pinned                                bool
	DamagedBlocks, BlockedLanes           int64
	// First 32 damaged block offsets. Counts include every block.
	Offsets []int64
	Output  string
}

func addLane(lane, data []byte) {
	subtle.XORBytes(lane, lane, data)
}

// Protect reads a complete trusted original. The caller either supplies a
// known SHA-256 or explicitly chooses to trust the present local bytes.
func Protect(ctx context.Context, model, recovery, pin string, trustLocal bool) (r Report, err error) {
	if err := ctx.Err(); err != nil {
		return r, err
	}
	if err := validatePin(pin); err != nil {
		return r, err
	}
	if (pin == "") != trustLocal {
		return r, errors.New("choose exactly one of -sha256 HEX and -trust-local")
	}
	f, info, err := openInput(model)
	if err != nil {
		return r, err
	}
	defer f.Close()
	l, err := plan(info.Size())
	if err != nil {
		return r, err
	}
	if err = checkHeader(f); err != nil {
		return r, err
	}
	tmp, err := newStage(recovery, l.bytes())
	if err != nil {
		return r, err
	}
	defer discard(tmp, &err)
	fileHash, seal := newWholeDigest(l.size), sha256.New()
	defer fileHash.stop()
	buf := bufio.NewWriterSize(tmp, 1<<20)
	w := io.MultiWriter(buf, seal)
	var prefix [header]byte
	copy(prefix[:], magic)
	binary.LittleEndian.PutUint64(prefix[8:], uint64(l.size))
	if _, err = w.Write(prefix[:]); err != nil {
		return r, err
	}

	in := bufio.NewReaderSize(measured(ctx, f, "protect", l.size), 1<<20)
	parity := make([]byte, maxLanes*block)
	data := make([]byte, block)
	for first := int64(0); first < l.blocks; first += l.perGroup {
		count, lanes := l.group(first)
		p := parity[:lanes*block]
		clear(p)
		for j := 0; j < count; j++ {
			b := data[:l.length(first+int64(j))]
			if _, err = io.ReadFull(in, b); err != nil {
				return r, err
			}
			fileHash.add(b)
			sum := sha256.Sum256(b)
			if _, err = w.Write(sum[:]); err != nil {
				return r, err
			}
			off := (j % lanes) * block
			addLane(p[off:off+len(b)], b)
		}
		if _, err = w.Write(p); err != nil {
			return r, err
		}
	}
	sum := fileHash.sum()
	if !matches(pin, sum) {
		return r, errors.New("model SHA-256 mismatch, refusing to establish a baseline")
	}
	if _, err = w.Write(sum); err != nil {
		return r, err
	}
	if _, err = buf.Write(seal.Sum(nil)); err != nil {
		return r, err
	}
	if err = buf.Flush(); err != nil {
		return r, err
	}
	if err = tmp.Sync(); err != nil {
		return r, err
	}
	st, err := tmp.Stat()
	if err != nil {
		return r, err
	}
	check, base, err := readFooter(tmp, st, hex.EncodeToString(sum))
	if err != nil {
		return r, err
	}
	if check != l || !bytes.Equal(base[:], sum) {
		return r, errors.New("recovery header readback failed")
	}
	checkHash := sha256.New()
	if _, err = io.CopyBuffer(checkHash, measured(ctx, io.NewSectionReader(tmp, 0, l.bytes()-digest), "verify-recovery", l.bytes()-digest), make([]byte, 1<<20)); err != nil {
		return r, err
	}
	var stored [digest]byte
	if _, err = tmp.ReadAt(stored[:], l.bytes()-digest); err != nil {
		return r, err
	}
	if !bytes.Equal(stored[:], seal.Sum(nil)) || !bytes.Equal(stored[:], checkHash.Sum(nil)) {
		return r, errors.New("recovery data readback failed")
	}
	if err = unchanged(f, info); err != nil {
		return r, err
	}
	if err = ctx.Err(); err != nil {
		return r, err
	}
	if err = publish(tmp, recovery); err != nil {
		return r, err
	}
	return Report{Status: "protected", ModelBytes: l.size, InputBytes: l.size, RecoveryBytes: l.bytes(), SHA256: hex.EncodeToString(sum), ActualSHA256: hex.EncodeToString(sum), Pinned: pin != "", Output: recovery}, nil
}

// Verify checks every block. Without an output path the only result is a
// report. With an output path it reconstructs damaged blocks into a fresh
// staged copy and verifies the entire staged file before making it visible.
func Verify(ctx context.Context, model, recovery, pin, out string) (Report, error) {
	// Always finish a read-only pass before allocating a potentially large
	// output. A healthy or unrecoverable model needs no working disk space.
	r, err := scan(ctx, model, recovery, pin, out, false)
	if err != nil || out == "" || r.Status != "recoverable" {
		return r, err
	}
	// Too many corrections to keep in the bounded in-memory plan.
	// Preserve the original streamed reconstruction for dense damage.
	repaired, err := scan(ctx, model, recovery, r.SHA256, out, true)
	repaired.Pinned = r.Pinned
	return repaired, err
}

type correction struct {
	offset int64
	data   []byte
}

// Copy the already checked source into a fresh stage and apply only the
// independently verified reconstructions. The entire output must still
// pass SHA-256 readback before publication. No output is opened until the
// read-only pass has verified the sidecar, counts and input identity.
func copyCorrected(ctx context.Context, f *os.File, length int64, tmp *os.File, patches []correction) error {
	source := measured(ctx, io.NewSectionReader(f, 0, length), "repair", length)
	// Hide File.ReadFrom so the copy uses this bounded sequential buffer.
	n, err := io.CopyBuffer(struct{ io.Writer }{tmp}, source, make([]byte, 1<<20))
	if err != nil {
		return err
	}
	if n != length {
		return io.ErrUnexpectedEOF
	}
	for _, patch := range patches {
		if err = ctx.Err(); err != nil {
			return err
		}
		if _, err = tmp.WriteAt(patch.data, patch.offset); err != nil {
			return err
		}
	}
	return nil
}

func scan(ctx context.Context, model, recovery, pin, out string, stage bool) (report Report, err error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if err := validatePin(pin); err != nil {
		return Report{}, err
	}
	f, info, err := openInput(model)
	if err != nil {
		return Report{}, err
	}
	defer f.Close()
	side, si, err := openInput(recovery)
	if err != nil {
		return Report{}, err
	}
	defer side.Close()
	l, expected, err := readFooter(side, si, pin)
	if err != nil {
		return Report{}, err
	}
	if info.Size() > l.size {
		return Report{}, errors.New("input is longer than the protected model")
	}
	if l.size-info.Size() > maxLanes*block {
		return Report{}, errors.New("too many trailing bytes missing for this recovery format")
	}
	if os.SameFile(info, si) {
		return Report{}, errors.New("model and recovery file must be distinct")
	}
	var tmp *os.File
	var staged *bufio.Writer
	var patches []correction
	var patchLimit int64
	if !stage && out != "" {
		count, planErr := ZMathCall("repair_capacity", []int64{l.size})
		if planErr == nil && count > 0 && count <= 16 {
			patchLimit = count
		}
	}
	if stage {
		tmp, err = newStage(out, l.size)
		if err != nil {
			return Report{}, err
		}
		defer discard(tmp, &err)
		staged = bufio.NewWriterSize(tmp, 1<<20)
	}
	r := Report{ModelBytes: l.size, InputBytes: info.Size(), RecoveryBytes: si.Size(), SHA256: hex.EncodeToString(expected[:]), Pinned: pin != ""}
	phase := "check"
	if tmp != nil {
		phase = "repair"
	}
	in := bufio.NewReaderSize(measured(ctx, f, phase, info.Size()), 1<<20)
	actual, seal := newWholeDigest(info.Size()), sha256.New()
	defer actual.stop()
	stream := io.TeeReader(io.NewSectionReader(side, 0, si.Size()-digest), seal)
	if _, err = io.CopyN(io.Discard, stream, header); err != nil {
		return Report{}, err
	}
	sums := make([]byte, maxLanes*depth*digest)
	parity := make([]byte, maxLanes*block)
	data := make([]byte, block)
	var zero [block]byte
	for first := int64(0); first < l.blocks; first += l.perGroup {
		count, lanes := l.group(first)
		p := parity[:lanes*block]
		if _, err = io.ReadFull(stream, sums[:count*digest]); err != nil {
			return Report{}, err
		}
		if _, err = io.ReadFull(stream, p); err != nil {
			return Report{}, err
		}
		// 0 = healthy, positive = local index plus one, negative = ambiguous.
		var missing [maxLanes]int
		for j := 0; j < count; j++ {
			idx := first + int64(j)
			pos := idx * block
			b := data[:l.length(idx)]
			n := max(int64(0), min(int64(len(b)), info.Size()-pos))
			if _, err = io.ReadFull(in, b[:n]); err != nil {
				return Report{}, err
			}
			clear(b[n:])
			actual.add(b[:n])
			sum := sha256.Sum256(b)
			lane := j % lanes
			if n != int64(len(b)) || !bytes.Equal(sum[:], sums[j*digest:(j+1)*digest]) {
				r.DamagedBlocks++
				if len(r.Offsets) < 32 {
					r.Offsets = append(r.Offsets, pos)
				}
				switch {
				case missing[lane] == 0:
					missing[lane] = j + 1
				case missing[lane] > 0:
					missing[lane] = -1
					r.BlockedLanes++
				}
			} else {
				off := lane * block
				addLane(p[off:off+len(b)], b)
			}
			if staged != nil {
				if _, err = staged.Write(b); err != nil {
					return Report{}, err
				}
			}
		}
		if staged != nil {
			if err = staged.Flush(); err != nil {
				return Report{}, err
			}
		}
		for lane, m := range missing[:lanes] {
			recovered := p[lane*block : (lane+1)*block]
			if m < 0 {
				continue
			}
			if m == 0 {
				if !bytes.Equal(recovered, zero[:]) {
					return Report{}, errors.New("parity mismatch in a clean lane")
				}
				continue
			}
			j := m - 1
			idx := first + int64(j)
			n := l.length(idx)
			sum := sha256.Sum256(recovered[:n])
			if !bytes.Equal(sum[:], sums[j*digest:(j+1)*digest]) || !bytes.Equal(recovered[n:], zero[n:]) {
				return Report{}, fmt.Errorf("cannot verify reconstructed block %d", idx)
			}
			if tmp == nil && int64(len(patches)) < patchLimit {
				patches = append(patches, correction{idx * block, bytes.Clone(recovered[:n])})
			}
			if tmp != nil {
				if _, err = tmp.WriteAt(recovered[:n], idx*block); err != nil {
					return Report{}, err
				}
			}
		}
	}
	var footer, stored [digest]byte
	if _, err = io.ReadFull(stream, footer[:]); err != nil {
		return Report{}, err
	}
	if _, err = side.ReadAt(stored[:], si.Size()-digest); err != nil {
		return Report{}, err
	}
	if stored != [digest]byte(seal.Sum(nil)) || footer != expected {
		return Report{}, errors.New("recovery file checksum mismatch")
	}
	if err = unchanged(side, si); err != nil {
		return Report{}, err
	}
	if err = unchanged(f, info); err != nil {
		return Report{}, err
	}
	inputSum := actual.sum()
	r.ActualSHA256 = hex.EncodeToString(inputSum)
	if err = ctx.Err(); err != nil {
		return Report{}, err
	}
	switch {
	case r.DamagedBlocks == 0:
		if !bytes.Equal(inputSum, expected[:]) {
			return Report{}, errors.New("whole model SHA-256 mismatch")
		}
		r.Status = "healthy"
	case r.BlockedLanes != 0:
		r.Status = "unrecoverable"
	case tmp == nil && (out == "" || int64(len(patches)) != r.DamagedBlocks):
		r.Status = "recoverable"
	default:
		if tmp == nil {
			tmp, err = newStage(out, l.size)
			if err != nil {
				return Report{}, err
			}
			defer discard(tmp, &err)
			if err = copyCorrected(ctx, f, info.Size(), tmp, patches); err != nil {
				return Report{}, err
			}
		}
		if err = tmp.Sync(); err != nil {
			return Report{}, err
		}
		if err = checkHeader(tmp); err != nil {
			return Report{}, err
		}
		restored, err := hashFile(ctx, tmp)
		if err != nil {
			return Report{}, err
		}
		if restored != expected {
			return Report{}, errors.New("repaired file failed full SHA-256 readback")
		}
		if err = ctx.Err(); err != nil {
			return Report{}, err
		}
		if err = unchanged(side, si); err != nil {
			return Report{}, err
		}
		if err = unchanged(f, info); err != nil {
			return Report{}, err
		}
		if err = publish(tmp, out); err != nil {
			return Report{}, err
		}
		r.Status = "repaired"
		r.Output = out
	}
	return r, nil
}
