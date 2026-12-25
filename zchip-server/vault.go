package main

// The V14 weight vault: self-checking storage behaviour.
//
// This is the functional behaviour P2 and P3 already proved: words in
// a stored stream are validated on read; damage within two bit flips
// is uniquely recovered; anything further is a strict reject, never a
// best guess. Following the FR-FP4 reporting discipline adopted in
// ARCHITECTURE.md section 3.2, detected / recovered / rejected are
// three separate counters everywhere they appear.
//
// The scrubber works on the packed word stream format used by the P3
// storage pipeline: 14-bit V14 words bit-packed LSB-first (the same
// packing as PackWords), with the word count supplied by the caller
// (in a full vault file it comes from the file's own header).

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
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
	v.counters.Valid += c.Valid
	v.counters.Detected += c.Detected
	v.counters.Recovered += c.Recovered
	v.counters.Rejected += c.Rejected
	v.counters.Files += c.Files
	v.counters.Bytes += c.Bytes
	for i := range v.counters.ByCodebook {
		v.counters.ByCodebook[i].Valid += c.ByCodebook[i].Valid
		v.counters.ByCodebook[i].Detected += c.ByCodebook[i].Detected
		v.counters.ByCodebook[i].Recovered += c.ByCodebook[i].Recovered
		v.counters.ByCodebook[i].Rejected += c.ByCodebook[i].Rejected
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
// rewritten.
func ScrubPackedFile(path string, wordCount int) (VaultCounters, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return VaultCounters{}, err
	}
	words, err := UnpackWords(data, wordCount)
	if err != nil {
		return VaultCounters{}, fmt.Errorf("unpacking %s: %w", path, err)
	}
	c := ScrubWords(words)
	c.Files = 1
	c.Bytes = int64(len(data))
	if c.Recovered > 0 && c.Rejected == 0 {
		if err := os.WriteFile(path, PackWords(words), 0o644); err != nil {
			return c, fmt.Errorf("writing repaired %s: %w", path, err)
		}
	}
	return c, nil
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
	if len(roleMapBits) < (len(rowLen)+7)/8 {
		return VaultCounters{}, fmt.Errorf("role map too short: %d bytes for %d rows", len(roleMapBits), len(rowLen))
	}
	total := 0
	for r, n := range rowLen {
		if n < 0 {
			return VaultCounters{}, fmt.Errorf("row %d has negative length %d", r, n)
		}
		total += n
	}
	if total != wordCount {
		return VaultCounters{}, fmt.Errorf("row lengths total %d words, caller supplied %d", total, wordCount)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return VaultCounters{}, err
	}
	words, err := UnpackWords(data, wordCount)
	if err != nil {
		return VaultCounters{}, fmt.Errorf("unpacking %s: %w", path, err)
	}
	var c VaultCounters
	off := 0
	for r, n := range rowLen {
		cb := int((roleMapBits[r/8] >> uint(r%8)) & 1)
		scrubSpan(&c, words[off:off+n], cb)
		off += n
	}
	c.Files = 1
	c.Bytes = int64(len(data))
	if c.Recovered > 0 && c.Rejected == 0 {
		if err := os.WriteFile(path, PackWords(words), 0o644); err != nil {
			return c, fmt.Errorf("writing repaired %s: %w", path, err)
		}
	}
	return c, nil
}

// ScrubAgentWeights runs the vault check over the agent's own
// weights file (AGENT.md section 3: the product protects its own
// brain first). It verifies without decoding the whole model: every
// tensor's words are unpacked, validated, recovered where possible,
// and counted. A reject anywhere is reported, not repaired — the
// agent file is replaced only by an update, never edited in place.
func ScrubAgentWeights(path string) (VaultCounters, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return VaultCounters{}, err
	}
	if len(data) < 12 || string(data[:8]) != agentMagic {
		return VaultCounters{}, fmt.Errorf("%s: not a ZCMIND14 file", path)
	}
	hlen := int(binary.LittleEndian.Uint32(data[8:12]))
	if 12+hlen > len(data) {
		return VaultCounters{}, fmt.Errorf("%s: header overruns file", path)
	}
	var header mindHeader
	if err := json.Unmarshal(data[12:12+hlen], &header); err != nil {
		return VaultCounters{}, err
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
		off += t.Rows * 4
		packedBytes := (t.Count*14 + 7) / 8
		if off+packedBytes > len(body) {
			return total, fmt.Errorf("%s: body too short for %s", path, t.Name)
		}
		words, err := UnpackWords(body[off:off+packedBytes], t.Count)
		if err != nil {
			return total, err
		}
		off += packedBytes
		for _, w := range words {
			switch {
			case Valid14(w):
				total.Valid++
			default:
				total.Detected++
				if Recover14(w) >= 0 {
					total.Recovered++
				} else {
					total.Rejected++
				}
			}
		}
	}
	// The agent weights format assigns every word to V14.
	total.ByCodebook[CodebookV14] = CodebookCounters{
		Valid: total.Valid, Detected: total.Detected,
		Recovered: total.Recovered, Rejected: total.Rejected}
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
