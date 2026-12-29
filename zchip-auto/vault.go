package main

// The V14 weight vault: self-checking storage behaviour.
//
// This is the functional behaviour P2 and P3 already proved: words in
// a stored stream are validated on read; damage within two bit flips
// is uniquely recovered. Inputs outside every codeword's recovery
// radius are rejected. Following the FR-FP4 reporting discipline in
// ARCHITECTURE.md section 3.2, detected / recovered / rejected are
// three separate counters everywhere they appear.
//
// The scrubber works on the packed word stream format used by the P3
// storage pipeline: 14-bit V14 words bit-packed LSB-first (the same
// packing as PackWords), with the word count supplied by the caller
// (in a full vault file it comes from the file's own header).

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// VaultCounters are the vault's three FR-FP4 counters.
type VaultCounters struct {
	Valid     int64 `json:"valid"`
	Detected  int64 `json:"detected"`
	Recovered int64 `json:"recovered"`
	Rejected  int64 `json:"rejected"`
	Files     int64 `json:"files_scrubbed"`
	Bytes     int64 `json:"bytes_scrubbed"`
	// ByCodebook splits the four word counters by assigned codebook
	// (index CodebookV14 / CodebookFp). A v1 scrub assigns every word
	// to V14, so its split is the totals under V14 and zeros under
	// F'; a stored form v2 scrub fills both sides. Either way the
	// split sums to the totals.
	ByCodebook [2]CodebookCounters `json:"by_codebook"`
}

// CodebookCounters is one codebook's share of the FR-FP4 counters
// in a stored form v2 scrub.
type CodebookCounters struct {
	Valid     int64 `json:"valid"`
	Detected  int64 `json:"detected"`
	Recovered int64 `json:"recovered"`
	Rejected  int64 `json:"rejected"`
}

// Vault holds the running counters for the service. Safe for
// concurrent use.
type Vault struct {
	mu       sync.Mutex
	counters VaultCounters
}

func NewVault() *Vault { return &Vault{} }

// Counters returns a snapshot of the running totals.
func (v *Vault) Counters() VaultCounters {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.counters
}

func (v *Vault) add(c VaultCounters) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.counters.add(c)
}

// Add to a private result, or to a shared vault under its existing lock.
func (v *VaultCounters) add(c VaultCounters) {
	v.Valid += c.Valid
	v.Detected += c.Detected
	v.Recovered += c.Recovered
	v.Rejected += c.Rejected
	v.Files += c.Files
	v.Bytes += c.Bytes
	for i := range v.ByCodebook {
		v.ByCodebook[i].Valid += c.ByCodebook[i].Valid
		v.ByCodebook[i].Detected += c.ByCodebook[i].Detected
		v.ByCodebook[i].Recovered += c.ByCodebook[i].Recovered
		v.ByCodebook[i].Rejected += c.ByCodebook[i].Rejected
	}
}

// ScrubWords validates a slice of words in place: damaged words
// within two flips are rewritten to their recovered codeword. It
// returns the per-call counters. Rejected words are left untouched
// and counted; the caller decides what a reject means (the vault
// itself never guesses).
func ScrubWords(words []uint16) VaultCounters {
	var c VaultCounters
	scrubSpan(&c, words, CodebookV14)
	return c
}

// scrubSpan validates words in place against the single codebook
// cb, accumulating into c's totals and into c's split for cb.
func scrubSpan(c *VaultCounters, words []uint16, cb int) {
	split := &c.ByCodebook[cb]
	for i, w := range words {
		if ValidFor(cb, w) {
			c.Valid++
			split.Valid++
			continue
		}
		c.Detected++
		split.Detected++
		if p := RecoverFor(cb, w); p >= 0 {
			words[i] = CodewordFor(cb, p)
			c.Recovered++
			split.Recovered++
		} else {
			c.Rejected++
			split.Rejected++
		}
	}
}

// ScrubWordsAssigned is the stored form v2 scrub: words[i] is
// validated, recovered or rejected ONLY against the codebook
// assign[i] selects (CodebookV14 / CodebookFp) — the wrong-codebook
// rule of ARCHITECTURE.md's stored form v2 amendment. A word that is
// a codeword of the other table but not of its assigned one is
// detected, never valid; recovery rewrites it to an assigned-table
// codeword or not at all. Counters are returned in total and split
// by assigned codebook. assign must have the same length as words
// and contain only role bits; anything else is a programming error
// and panics via the table index, like a slice bounds violation.
func ScrubWordsAssigned(words []uint16, assign []uint8) VaultCounters {
	var c VaultCounters
	for i := 0; i < len(words); {
		j := i + 1
		for j < len(words) && assign[j] == assign[i] {
			j++
		}
		scrubSpan(&c, words[i:j], int(assign[i]))
		i = j
	}
	return c
}

// ScrubPackedFile scrubs a file of LSB-first bit-packed V14 words.
// Words that recover are repaired in the file; rejected words are
// reported in the returned counters and left as they are. The repair
// write only happens when at least one word was recovered and no
// word was rejected — a file with a reject is never silently
// rewritten. A successful repair leaves the original in a unique
// <filename>.bak-* file in the same directory.
func ScrubPackedFile(path string, wordCount int) (VaultCounters, error) {
	return scrubPacked(path, wordCount, packedLayout{})
}

// ScrubPackedFileV2 scrubs a stored form v2 packed word file: the
// word stream of a v2 artefact, whose rows are assigned codebooks
// by the artefact's role map. rowLen gives each row's word count in
// manifest order (the rows must total wordCount); roleMapBits is
// the role map as shipped — one bit per row, manifest order,
// LSB-first within each byte, 0 = V14, 1 = F'. Each row's words are
// validated, recovered or rejected only against that row's assigned
// table. The repair rule is the v1 rule: the file is rewritten only
// when at least one word was recovered and none was rejected.
func ScrubPackedFileV2(path string, wordCount int, rowLen []int, roleMapBits []byte) (VaultCounters, error) {
	if wordCount < 0 {
		return VaultCounters{}, fmt.Errorf("negative word count %d", wordCount)
	}
	if len(roleMapBits) < (len(rowLen)+7)/8 {
		return VaultCounters{}, fmt.Errorf("role map too short: %d bytes for %d rows", len(roleMapBits), len(rowLen))
	}
	total := 0
	for r, n := range rowLen {
		if n < 0 || n > wordCount-total {
			return VaultCounters{}, fmt.Errorf("row %d has invalid length %d for %d remaining words", r, n, wordCount-total)
		}
		total += n
	}
	if total != wordCount {
		return VaultCounters{}, fmt.Errorf("row lengths total %d words, caller supplied %d", total, wordCount)
	}
	return scrubPacked(path, wordCount, packedLayout{rows: rowLen, roles: roleMapBits})
}

// Require a whole packed stream. With a smaller caller-supplied
// count, re-packing just the prefix would destroy the suffix.
func scrubPacked(path string, n int, layout packedLayout) (VaultCounters, error) {
	want, err := packedSize(n)
	if err != nil {
		return VaultCounters{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return VaultCounters{}, err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(want) {
		return VaultCounters{}, fmt.Errorf("%s: expected a regular file of exactly %d bytes for %d words", path, want, n)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return VaultCounters{}, err
	}
	if err := checkPackedSize(data, n); err != nil {
		return VaultCounters{}, fmt.Errorf("%s: %w", path, err)
	}
	var c VaultCounters
	if layout.rows == nil {
		c = localFileScans.scan(data, n, len(data))
	} else {
		c = layout.scan(data, n, nil)
	}
	c.Files = 1
	c.Bytes = int64(len(data))
	if c.Recovered == 0 || c.Rejected != 0 {
		return c, nil
	}
	// Allocate a second packed buffer only when a complete repair is
	// possible. The original stays intact for verification and backup.
	repaired := bytes.Clone(data)
	layout.scan(data, n, repaired)
	if check := layout.scan(repaired, n, nil); check.Valid != int64(n) || check.Detected != 0 {
		return c, fmt.Errorf("%s: repaired words failed validation", path)
	}
	if err := replacePacked(path, info, data, repaired); err != nil {
		return c, fmt.Errorf("repairing %s: %w", path, err)
	}
	return c, nil
}

// Check the actual bytes on disk without allocating another file-sized slice.
func verifyPackedCopy(path string, data []byte) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return verifyPackedHandle(f, data)
}
func verifyPackedHandle(f *os.File, data []byte) error {
	path := f.Name()
	// Compare directly against the buffer already in memory. This avoids
	// hashing both the source and the staged copy, and includes the EOF.
	buf := make([]byte, min(len(data), 256<<10))
	for len(data) > 0 {
		n := min(len(data), len(buf))
		if _, err := io.ReadFull(f, buf[:n]); err != nil {
			return err
		}
		if !bytes.Equal(buf[:n], data[:n]) {
			return fmt.Errorf("%s: contents changed during repair", path)
		}
		data = data[n:]
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return fmt.Errorf("%s: expected end of file", path)
	}
	return nil
}

// CreateTemp uses exclusive creation, so prior backups cannot be overwritten.
func stagePacked(dir, pattern string, data []byte) (string, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err == nil {
		err = verifyPackedHandle(f, data)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// The only write to the live path is a same-directory rename, after both
// copies are complete. Refuse stale input, including same-size edits.
func replacePacked(path string, info os.FileInfo, original, repaired []byte) error {
	if info.Mode().Perm()&0222 == 0 {
		return fmt.Errorf("read-only target")
	}
	// Directory write access alone must not bypass a file's write restrictions.
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := stagePacked(dir, ".zchip-repair-*", repaired)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err := os.Chmod(tmp, info.Mode().Perm()); err != nil {
		return err
	}
	backup, guard := linkOriginal(path, tmp, info)
	if guard == nil {
		backup, err = stagePacked(dir, filepath.Base(path)+".bak-*", original)
		if err != nil {
			return fmt.Errorf("saving original: %w", err)
		}
	}
	if err := verifyPackedCopy(path, original); err != nil {
		if guard != nil {
			guard.Close()
		}
		os.Remove(backup)
		return err
	}
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, current) || current.Mode() != info.Mode() || !current.ModTime().Equal(info.ModTime()) {
		if guard != nil {
			guard.Close()
		}
		os.Remove(backup)
		return fmt.Errorf("target changed during repair")
	}
	// Windows requires the target handle to close before replacement.
	if guard != nil {
		guard.Close()
	}
	if err := os.Rename(tmp, path); err != nil {
		// A scheduled scrub may retry indefinitely. Avoid accumulating
		// duplicate backups if the original is still in place.
		if verifyPackedCopy(path, original) == nil {
			os.Remove(backup)
			return err
		}
		return fmt.Errorf("replacement failed (backup at %s): %w", backup, err)
	}
	return nil
}

// ScrubAgentWeights runs the vault check over the agent's own
// weights file (AGENT.md section 3: the product protects its own
// brain first). It verifies without decoding the whole model: every
// tensor's words are checked directly in the packed representation.
// This check reports counts only. It never changes the agent file.
func ScrubAgentWeights(path string) (VaultCounters, error) {
	return localFileScans.scrubAgentWeights(path)
}

func (p *packedFilePlan) scrubAgentWeights(path string) (VaultCounters, error) {
	data, err := readMindFile(path)
	if err != nil {
		return VaultCounters{}, err
	}
	return p.scrubMindSnapshot(path, data)
}

func (p *packedFilePlan) scrubMindSnapshot(path string, data []byte) (VaultCounters, error) {
	if len(data) < 12 || string(data[:8]) != agentMagic {
		return VaultCounters{}, fmt.Errorf("%s: not a ZCMIND14 file", path)
	}
	hlen := int(binary.LittleEndian.Uint32(data[8:12]))
	if hlen < 0 || hlen > len(data)-12 {
		return VaultCounters{}, fmt.Errorf("%s: header overruns file", path)
	}
	var header mindHeader
	if err := json.Unmarshal(data[12:12+hlen], &header); err != nil {
		return VaultCounters{}, err
	}
	if header.Format != 1 {
		return VaultCounters{}, fmt.Errorf("%s: unsupported format version %d", path, header.Format)
	}
	if err := validateMindHeader(header); err != nil {
		return VaultCounters{}, fmt.Errorf("%s: %w", path, err)
	}
	body := data[12+hlen:]
	var total VaultCounters
	total.Files = 1
	total.Bytes = int64(len(data))
	off := 0
	for _, t := range header.Tensors {
		if t.Rows*4 > len(body)-off {
			return total, fmt.Errorf("%s: body too short for scale table of %s", path, t.Name)
		}
		if !finiteScaleTable(body[off : off+t.Rows*4]) {
			return total, fmt.Errorf("%s: non-finite scale in %s", path, t.Name)
		}
		off += t.Rows * 4
		packedBytes := (t.Count*14 + 7) / 8
		if packedBytes > len(body)-off {
			return total, fmt.Errorf("%s: body too short for %s", path, t.Name)
		}
		// Keep partial counts consistent if a later tensor is truncated.
		if err := checkPackedSize(body[off:off+packedBytes], t.Count); err != nil {
			return total, err
		}
		total.add(p.scan(body[off:off+packedBytes], t.Count, len(data)))
		off += packedBytes
	}
	if off != len(body) {
		return total, fmt.Errorf("unexpected data after final tensor")
	}
	return total, nil
}

// SHA256File is the plain classical control used by the benchmark
// mode: the fastest dumb thing a user could do instead of a vault
// scrub is hash the file. It exists so before/after numbers have an
// honest baseline (ARCHITECTURE.md section 6).
func SHA256File(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	h := sha256.New()
	return io.Copy(h, f)
}
