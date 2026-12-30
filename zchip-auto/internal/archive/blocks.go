//go:build windows && amd64

package archive

import (
	"bytes"

	"encoding/binary"
	"errors"
	"fmt"

	"runtime"
)

const (
	normalBlock = 1 << 20
	probeWidth  = 4096
)

type strategy int

const (
	allDeflate strategy = iota
	even
	spiral
	coupled
	reverse
	mixed
)

var methods = []string{"deflate", "even", "spiral", "coupled", "reverse", "mixed"}

type options struct {
	scratch  *queueScratch
	control  *controller
	notify   *uiEvent
	trace    bool
	signal   string
	route    string
	tuned    bool
	lanes    int
	block    int
	policy   strategy
	baseline bool
	level    int
}

func standard() options { return options{lanes: 2, block: normalBlock, policy: spiral, level: 6} }
func (cfg options) validate() error {
	if cfg.block < 131072 || cfg.block > 8388608 || cfg.lanes < 1 || cfg.lanes > 4 || cfg.policy < 0 || int(cfg.policy) >= len(methods) || cfg.level < 1 || cfg.level > 9 {
		return errors.New("invalid encoding settings")
	}
	return nil
}

func checked(name string, values ...int64) (int, error) {
	v, err := ZMathCall(name, values)
	if err != nil {
		return 0, fmt.Errorf("ZMath controller %s: %w", name, err)
	}
	return int(v), nil
}
func (cfg options) units(n, total int64) (int, error) {
	if err := cfg.validate(); err != nil {
		return 0, err
	}
	if cfg.baseline {
		return 1, nil
	}
	return checked("units", int64(min(runtime.NumCPU(), runtime.GOMAXPROCS(0))), n, total, int64(cfg.lanes))
}
func offset(policy strategy, seq, arm, length int) (int, error) {
	if arm < 0 || arm >= 4 || seq < 0 || length < 4*probeWidth || length > 8388608 {
		return 0, errors.New("invalid sampling window")
	}
	row := phaseROM[4*(seq%20)+arm]
	var mark int64
	word := row[0]
	switch policy {
	case even:
		mark = 32768
	case spiral:
		mark = row[2]
	case coupled:
		mark = row[3]
	case reverse:
		mark = row[4]
		word = row[1]
	case mixed:
		mark = (row[2] + row[3] + row[4]) / 3
	default:
		return 0, errors.New("invalid sampling strategy")
	}
	n, err := checked("probe_offset", int64(length), probeWidth, int64(arm), mark, word)
	if err != nil {
		return 0, err
	}
	if n < length*arm/4 || n+probeWidth > length*(arm+1)/4 {
		return 0, errors.New("sample outside its quarter")
	}
	return n, nil
}

// Each CPU worker owns its match table, compressor and histogram.
// Only the caller writes ZIP entries. ZMath decides the probe positions and
// whether the measured statistics allow bypassing the dictionary search.
type encoder struct {
	table [8192]uint32
	codec streamCodec
	chip  unitState
	cfg   options
}

func (e *encoder) plain(seq int, src []byte) (bool, error) {
	if e.cfg.policy == allDeflate || len(src) < 131072 {
		return false, nil
	}
	var bins [256]int64
	var copies, runs, votes int64
	clear(e.table[:])
	positions, err := e.samples(seq, len(src))
	if err != nil {
		return false, err
	}
	for _, start := range positions {
		sample := src[start : start+probeWidth]
		var part [256]int32
		var same int64
		prev := sample[0] ^ 255
		for _, c := range sample {
			part[c]++
			if c == prev {
				same++
			}
			prev = c
		}
		var ss int64
		for i, c := range part {
			bins[i] += int64(c)
			ss += int64(c) * int64(c)
		}
		if 256*ss-probeWidth*probeWidth > 470*probeWidth || same > probeWidth/60 {
			// One biased arm makes the ZMath decision final. Avoid probes
			// of the rest of the buffer once the result is fixed.
			if e.cfg.route != "" && e.cfg.route != "classic" {
				return false, nil
			}
			votes++
		}
		runs += same
		// Also find repeated sequences inside each local sample.
		for k := 0; k+4 <= len(sample); k++ {
			q := binary.LittleEndian.Uint32(sample[k:])
			h := (q * 0x9e3779b1) >> 19
			if e.table[h] == q {
				copies++
			}
			e.table[h] = q
		}
	}
	var squares int64
	for _, c := range bins {
		squares += c * c
	}
	mode, err := checked("encode_mode", int64(len(src)), 4*probeWidth, squares, copies, runs, votes)
	if err != nil {
		return false, err
	}
	if mode != 1 {
		return false, nil
	}
	// A locally random sample may be part of a longer repeated pattern.
	// Include a block-wide check before taking the store path.
	clear(e.table[:])
	matches := 0
	for i := 0; i+4 <= len(src); i += 8 {
		q := binary.LittleEndian.Uint32(src[i:])
		h := (q * 0x9e3779b1) >> 19
		if e.table[h] == q {
			matches++
			if matches >= 8 {
				return false, nil
			}
		}
		e.table[h] = q
	}
	return true, nil
}

// Encode byte-aligned stored DEFLATE blocks. Only the last part of the
// last block sets BFINAL. All bytes are retained even for a bad prediction.
func literals(dst *bytes.Buffer, src []byte, final bool) {
	for {
		n := min(len(src), 65535)
		var header [5]byte
		if n == len(src) && final {
			header[0] = 1
		}
		binary.LittleEndian.PutUint16(header[1:3], uint16(n))
		binary.LittleEndian.PutUint16(header[3:5], ^uint16(n))
		dst.Write(header[:])
		dst.Write(src[:n])
		src = src[n:]
		if len(src) == 0 {
			return
		}
	}
}
func (e *encoder) encode(t *block) error {
	t.out.Reset()
	p, err := e.plain(t.seq, t.data)
	if err != nil {
		return err
	}
	t.plain = p
	t.shifted = p && t.reserved > len(t.data)
	if t.shifted {
		return nil
	}
	if p || len(t.data) == 0 {
		literals(&t.out, t.data, t.last)
		return nil
	}
	if e.codec == nil {
		e.codec, err = e.cfg.makeCodec()
		if err != nil {
			return err
		}
	}
	e.codec.Reset(&t.out)
	if _, err = e.codec.Write(t.data); err != nil {
		return err
	}
	// Flush ends on a byte boundary but does not terminate the stream.
	// The next encoder starts with no back references into prior data.
	if !t.last {
		return e.codec.Flush()
	}
	return e.codec.Close()
}
