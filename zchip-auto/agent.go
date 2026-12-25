package main

// The embedded-agent weights loader.
//
// The agent's brain ships as ONE self-contained file, zchip-mind.v14,
// in the format written by the model lane's exporter (mind/v14store.py,
// format 1, "ZCMIND14"). That format is the shipping form of the P3
// storage scheme (zchip/results/P3.md): every weight is a signed value
// in the pack5 range -16..15 stored as one V14 word, quantised per row
// with one float32 scale per row; words are bit-packed LSB-first.
//
// Layout: 8-byte magic "ZCMIND14" | uint32 LE header length | JSON
// header | body. The body holds, per tensor in header order: the
// float32 scales (one per row), then the tensor's packed V14 words.
//
// BACKPORT (25 Dec 2026, from the server edition's break-it pass,
// BREAK.md check B5): tensor dimensions from the JSON header are
// validated (validateMindHeader) before any slice arithmetic — a
// header declaring negative rows/counts previously reached slice
// bounds with negative lengths and panicked the process. The fix
// originated in zchip-server, whose loader shares this code; it is
// now here too, with its regression tests in the self-test.
//
// Zero configuration: the loader looks in a fixed set of places
// (FindAgentWeights) and needs no path, flag or setting from the user.
//
// Verification follows AGENT.md section 3: every word is validated on
// load. Words damaged within two bit flips are recovered and counted;
// a word that cannot be recovered rejects the whole file and the
// agent drops to rule-based mode, saying so, with the counters shown.

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

const agentMagic = "ZCMIND14"

// AgentMode is the agent's operating mode (AGENT.md sections 3-4).
type AgentMode string

const (
	// ModeModel: weights loaded and verified; the model is in use.
	ModeModel AgentMode = "model"
	// ModeRuleFallback: model unavailable or failed verification;
	// the deterministic rule mode is in use. Degraded but honest.
	ModeRuleFallback AgentMode = "rule-fallback"
)

// AgentStatus is what the status page shows about the agent.
type AgentStatus struct {
	Mode      AgentMode `json:"mode"`
	Reason    string    `json:"reason"`
	Path      string    `json:"path,omitempty"`
	Name      string    `json:"name,omitempty"`
	Tensors   int       `json:"tensors"`
	Values    int       `json:"values"`
	Valid     int       `json:"words_valid"`
	Recovered int       `json:"words_recovered"`
	Rejected  int       `json:"words_rejected"`
}

// mindHeader mirrors the JSON header of a format-1 ZCMIND14 file.
type mindHeader struct {
	Format    int               `json:"format"`
	Name      string            `json:"name"`
	Config    map[string]any    `json:"config"`
	Tokenizer map[string]any    `json:"tokenizer"`
	Tensors   []mindTensorEntry `json:"tensors"`
	Extra     map[string]any    `json:"extra"`
}

type mindTensorEntry struct {
	Name  string `json:"name"`
	Shape []int  `json:"shape"`
	Rows  int    `json:"rows"`
	Count int    `json:"count"`
}

// MindModel is a fully decoded, verified weights file.
type MindModel struct {
	Header mindHeader
	// Values holds the dequantised float32 tensors by name:
	// value = signed * scale[row], rows laid out along axis 0.
	Values map[string][]float32
	// Ints holds the recovered signed integers by tensor name.
	Ints   map[string][]int8
	Status AgentStatus
}

// FindAgentWeights implements zero-config discovery, in order:
// config override, beside the executable, the data directory, the
// working directory. Returns "" when no file is present.
func FindAgentWeights(cfg Config) string {
	candidates := []string{}
	if cfg.AgentWeightsPath != "" {
		candidates = append(candidates, cfg.AgentWeightsPath)
	}
	candidates = append(candidates,
		filepath.Join(exeDir(), "agent", "zchip-mind.v14"),
		filepath.Join(exeDir(), "zchip-mind.v14"),
	)
	if dir, err := DataDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(dir, "agent", "zchip-mind.v14"),
			filepath.Join(dir, "zchip-mind.v14"),
		)
	}
	candidates = append(candidates, "zchip-mind.v14")
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// LoadAgentWeights reads and verifies a ZCMIND14 file. On any
// verification failure it returns a nil model, a status in
// ModeRuleFallback with the reason and counters, and no error —
// falling back is a designed mode, not a crash (AGENT.md section 3).
// A non-nil error means the file could not even be parsed.
func LoadAgentWeights(path string) (*MindModel, AgentStatus, error) {
	status := AgentStatus{Mode: ModeRuleFallback, Path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		status.Reason = "weights file unreadable: " + err.Error()
		return nil, status, nil
	}
	if len(data) < 12 || string(data[:8]) != agentMagic {
		status.Reason = "bad magic: not a ZCMIND14 file"
		return nil, status, nil
	}
	hlen := int(binary.LittleEndian.Uint32(data[8:12]))
	if 12+hlen > len(data) {
		status.Reason = "header length runs past end of file"
		return nil, status, nil
	}
	var header mindHeader
	if err := json.Unmarshal(data[12:12+hlen], &header); err != nil {
		return nil, status, fmt.Errorf("parsing agent header: %w", err)
	}
	if header.Format != 1 {
		status.Reason = fmt.Sprintf("unsupported format version %d", header.Format)
		return nil, status, nil
	}
	if err := validateMindHeader(header); err != nil {
		status.Reason = "invalid tensor table: " + err.Error()
		return nil, status, nil
	}
	body := data[12+hlen:]
	model := &MindModel{
		Header: header,
		Values: make(map[string][]float32),
		Ints:   make(map[string][]int8),
	}
	status.Name = header.Name
	status.Tensors = len(header.Tensors)
	off := 0
	for _, t := range header.Tensors {
		// Scales: one float32 per row, stored raw in format 1.
		scaleBytes := t.Rows * 4
		if off+scaleBytes > len(body) {
			status.Reason = "body too short for scale table of " + t.Name
			return nil, status, nil
		}
		scales := make([]float32, t.Rows)
		for i := range scales {
			scales[i] = math.Float32frombits(binary.LittleEndian.Uint32(body[off+i*4:]))
		}
		off += scaleBytes
		// Words: bit-packed LSB-first, ceil(count*14/8) bytes.
		packedBytes := (t.Count*14 + 7) / 8
		if off+packedBytes > len(body) {
			status.Reason = "body too short for words of " + t.Name
			return nil, status, nil
		}
		words, err := UnpackWords(body[off:off+packedBytes], t.Count)
		if err != nil {
			status.Reason = "unpacking " + t.Name + ": " + err.Error()
			return nil, status, nil
		}
		off += packedBytes
		// Verify and decode every word.
		ints := make([]int8, t.Count)
		for i, w := range words {
			if p := PayloadOf(w); p >= 0 {
				status.Valid++
				ints[i] = int8(p - 16)
				continue
			}
			if p := Recover14(w); p >= 0 {
				status.Recovered++
				ints[i] = int8(p - 16)
				continue
			}
			status.Rejected++
			status.Reason = fmt.Sprintf(
				"word %d of tensor %s is damaged beyond two-flip recovery; agent weights rejected",
				i, t.Name)
			return nil, status, nil
		}
		// Dequantise: value = signed * scale[row]; a row is one
		// axis-0 slice (P3.md section "Transformation applied").
		rowLen := 0
		if t.Rows > 0 {
			rowLen = t.Count / t.Rows
		}
		values := make([]float32, t.Count)
		for i, q := range ints {
			row := 0
			if rowLen > 0 {
				row = i / rowLen
			}
			values[i] = float32(q) * scales[row]
		}
		model.Ints[t.Name] = ints
		model.Values[t.Name] = values
		status.Values += t.Count
	}
	status.Mode = ModeModel
	status.Reason = "weights verified and loaded"
	model.Status = status
	return model, status, nil
}

// WriteAgentWeights writes a format-1 ZCMIND14 file. It exists so the
// self-test (and later the packaging step) can produce a fixture in
// exactly the shipping format without any external tooling.
func WriteAgentWeights(path string, tensors []fixtureTensor) error {
	header := mindHeader{
		Format:  1,
		Name:    "ZChip Mind (self-test fixture)",
		Config:  map[string]any{"fixture": true},
		Tensors: []mindTensorEntry{},
	}
	var body []byte
	for _, t := range tensors {
		words := make([]uint16, len(t.ints))
		for i, q := range t.ints {
			w, ok := Pack5(int(q))
			if !ok {
				return fmt.Errorf("fixture value %d out of pack5 range", q)
			}
			words[i] = w
		}
		rows := len(t.scales)
		header.Tensors = append(header.Tensors, mindTensorEntry{
			Name: t.name, Shape: t.shape, Rows: rows, Count: len(t.ints),
		})
		for _, s := range t.scales {
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], math.Float32bits(s))
			body = append(body, b[:]...)
		}
		body = append(body, PackWords(words)...)
	}
	hb, err := json.Marshal(header)
	if err != nil {
		return err
	}
	out := make([]byte, 0, 12+len(hb)+len(body))
	out = append(out, agentMagic...)
	var lb [4]byte
	binary.LittleEndian.PutUint32(lb[:], uint32(len(hb)))
	out = append(out, lb[:]...)
	out = append(out, hb...)
	out = append(out, body...)
	return os.WriteFile(path, out, 0o644)
}

type fixtureTensor struct {
	name   string
	shape  []int
	scales []float32
	ints   []int8
}

var errAgentRejected = errors.New("agent weights rejected by verification")

// validateMindHeader rejects tensor tables whose dimensions cannot
// describe a real body: negative rows or counts (which otherwise
// reach slice expressions with negative lengths — BREAK.md B5), a
// positive word count with no rows to hold scales for it, and
// declared sizes beyond the engine-era sanity ceiling of 2^31
// words in one file. Allocation sizes stay bounded by the actual
// file length via the per-tensor body checks in the loaders; this
// validation is what makes those checks meaningful.
//
// Backported from zchip-server (break-it pass, 25 Dec 2026); the
// two editions' copies of this function must not diverge.
func validateMindHeader(h mindHeader) error {
	var total int64
	for _, t := range h.Tensors {
		if t.Rows < 0 || t.Count < 0 {
			return fmt.Errorf("tensor %s declares negative dimensions (rows=%d count=%d)", t.Name, t.Rows, t.Count)
		}
		if t.Count > 0 && t.Rows == 0 {
			return fmt.Errorf("tensor %s declares %d words but no scale rows", t.Name, t.Count)
		}
		total += int64(t.Count)
		if total > 1<<31 {
			return fmt.Errorf("declared word total exceeds 2^31")
		}
	}
	return nil
}
