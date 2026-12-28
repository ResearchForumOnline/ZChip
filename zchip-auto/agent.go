package main

// The embedded-agent weights loader.
//
// The agent's brain ships as ONE self-contained file, zchip-mind.v14,
// in the format written by the model lane's exporter (mind/v14store.py,
// format 1, "ZCMIND14"). That format is the shipping form of the P3
// storage scheme (zchip/results/P3.md): every weight is a signed value
// in -16..15 encoded as one zchip-offset16 V14 word. Quantisation uses
// one float32 scale per row. Words are bit-packed LSB-first.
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
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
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

	// SignedMapping reports how a successfully loaded model was decoded.
	SignedMapping string `json:"signed_mapping,omitempty"`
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

// MindModel holds verified weights. LoadAgentWeights retains every tensor.
// The bundled guide retains only the embedding values it actually uses.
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
// config override, beside the executable, the data directory. Returns "" when no file is present.
func FindAgentWeights(cfg Config) string {
	candidates := []string{}
	if cfg.AgentWeightsPath != "" {
		return cfg.AgentWeightsPath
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
	data, err := readMindFile(path)
	if err != nil {
		status.Reason = "weights file unreadable: " + err.Error()
		return nil, status, nil
	}
	return decodeMind(data, path)
}

// Decode the verified in-memory resource so a local file replacement between
// checking and opening cannot change the guide. The guide uses just the
// token embeddings, but its status must cover every tensor and codeword.
func loadBundledMind(path string) (*MindModel, AgentStatus, error) {
	if fmt.Sprintf("%x", sha256.Sum256(stockMind)) != mindSHA {
		return nil, AgentStatus{Mode: ModeRuleFallback, Path: path}, errors.New("invalid embedded weights")
	}
	return decodeMindTensors(stockMind, path, true)
}

func decodeMind(data []byte, path string) (*MindModel, AgentStatus, error) {
	return decodeMindTensors(data, path, false)
}

// guideOnly changes which results are retained, never which bytes are checked.
func decodeMindTensors(data []byte, path string, guideOnly bool) (*MindModel, AgentStatus, error) {
	status := AgentStatus{Mode: ModeRuleFallback, Path: path}
	if len(data) < 12 || string(data[:8]) != agentMagic {
		status.Reason = "bad magic: not a ZCMIND14 file"
		return nil, status, nil
	}
	hlen := int(binary.LittleEndian.Uint32(data[8:12]))
	if hlen < 0 || hlen > len(data)-12 {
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
	}
	if !guideOnly {
		model.Ints = make(map[string][]int8)
	}
	status.Name = header.Name
	status.Tensors = len(header.Tensors)
	off := 0
	for _, t := range header.Tensors {
		// Scales: one float32 per row, stored raw in format 1.
		scaleBytes := t.Rows * 4
		if scaleBytes > len(body)-off {
			status.Reason = "body too short for scale table of " + t.Name
			return nil, status, nil
		}
		scaleTable := body[off : off+scaleBytes]
		if !finiteScaleTable(scaleTable) {
			status.Reason = "non-finite scale in " + t.Name
			return nil, status, nil
		}
		off += scaleBytes
		// Words: bit-packed LSB-first, ceil(count*14/8) bytes.
		packedBytes := (t.Count*14 + 7) / 8
		if packedBytes > len(body)-off {
			status.Reason = "body too short for words of " + t.Name
			return nil, status, nil
		}
		packed := body[off : off+packedBytes]
		if err := checkPackedSize(packed, t.Count); err != nil {
			status.Reason = "unpacking " + t.Name + ": " + err.Error()
			return nil, status, nil
		}
		off += packedBytes
		var rejected int
		switch {
		case guideOnly && t.Name != "tok.weight":
			rejected = checkMindWords(packed, t.Count, nil, &status)
		case guideOnly:
			model.Values[t.Name], rejected = decodeGuideRows(packed, scaleTable, t.Count, t.Count/t.Rows, &status)
		default:
			ints := make([]int8, t.Count)
			rejected = unpackMind(packed, ints, &status)
			if rejected < 0 {
				model.Ints[t.Name] = ints
				scales := make([]float32, t.Rows)
				for i := range scales {
					scales[i] = math.Float32frombits(binary.LittleEndian.Uint32(scaleTable[i*4:]))
				}
				model.Values[t.Name] = expandRows(ints, scales)
			}
		}
		if rejected >= 0 {
			status.Reason = fmt.Sprintf("word %d of tensor %s is damaged beyond two-flip recovery; agent weights rejected", rejected, t.Name)
			return nil, status, nil
		}
		status.Values += t.Count
	}
	if off != len(body) {
		status.Reason = "unexpected data after final tensor"
		return nil, status, nil
	}
	status.Mode = ModeModel
	status.SignedMapping = "zchip-offset16"
	status.Reason = "weights verified and loaded"
	model.Status = status
	return model, status, nil
}

// The guide retains only scaled token values. A full block is a multiple of
// four words, so it always ends at a byte boundary, even mid-row.
func decodeGuideRows(data, scales []byte, count, width int, status *AgentStatus) ([]float32, int) {
	values := make([]float32, count)
	var scratch [1024]int8
	for base := 0; base < count; {
		n := min(len(scratch), count-base)
		size := (n*14 + 7) / 8
		if i := unpackMind(data[:size], scratch[:n], status); i >= 0 {
			return nil, base + i
		}
		for offset := 0; offset < n; {
			row := (base + offset) / width
			stop := min(n, (row+1)*width-base)
			scale := math.Float32frombits(binary.LittleEndian.Uint32(scales[row*4:]))
			dst := values[base+offset : base+stop]
			for j, q := range scratch[offset:stop] {
				dst[j] = float32(q) * scale
			}
			offset = stop
		}
		base += n
		data = data[size:]
	}
	return values, -1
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
// positive word count without a whole number of words per row, and
// declared sizes beyond the engine-era sanity ceiling of 2^31
// words in one file. Allocation sizes stay bounded by the actual
// file length via the per-tensor body checks in the loaders; this
// validation is what makes those checks meaningful.
//
// Backported from zchip-server (break-it pass, 25 Dec 2026); the
// two editions' copies of this function must not diverge.
func validateMindHeader(h mindHeader) error {
	if len(h.Tensors) == 0 {
		return errors.New("empty tensor table")
	}
	names := make(map[string]struct{}, len(h.Tensors))
	var total int64
	for _, t := range h.Tensors {
		if strings.TrimSpace(t.Name) == "" {
			return errors.New("missing tensor name")
		}
		if _, found := names[t.Name]; found {
			return fmt.Errorf("duplicate tensor name %q", t.Name)
		}
		names[t.Name] = struct{}{}
		if t.Rows < 0 || t.Count < 0 {
			return fmt.Errorf("tensor %s declares negative dimensions (rows=%d count=%d)", t.Name, t.Rows, t.Count)
		}
		if t.Count == 0 {
			return fmt.Errorf("tensor %s declares no words", t.Name)
		}
		if t.Rows == 0 {
			return fmt.Errorf("tensor %s declares %d words but no scale rows", t.Name, t.Count)
		}
		if t.Count%t.Rows != 0 {
			return fmt.Errorf("tensor %s cannot split %d words evenly across %d rows", t.Name, t.Count, t.Rows)
		}
		if t.Rows > math.MaxInt/4 || t.Count > (math.MaxInt-7)/14 {
			return fmt.Errorf("tensor %s dimensions overflow byte offsets", t.Name)
		}
		// Legacy tensors may omit shape. For explicitly shaped tensors,
		// check each dimension before multiplying to avoid int overflow.
		if len(t.Shape) != 0 {
			size := 1
			for _, dim := range t.Shape {
				if dim <= 0 || dim > t.Count/size {
					return fmt.Errorf("tensor %s has an invalid shape", t.Name)
				}
				size *= dim
			}
			if size != t.Count || (len(t.Shape) > 1 && t.Shape[0] != t.Rows) {
				return fmt.Errorf("tensor %s shape disagrees with its row or word count", t.Name)
			}
		}
		total += int64(t.Count)
		if total > 1<<31 {
			return fmt.Errorf("declared word total exceeds 2^31")
		}
	}
	return nil
}

// A raw float32 scale is outside the V14 codebook. Reject NaNs and
// infinities even when the packed words themselves are all valid.
func finiteScaleTable(data []byte) bool {
	for len(data) >= 4 {
		const exponentMask = 0x7f800000
		if binary.LittleEndian.Uint32(data)&exponentMask == exponentMask {
			return false
		}
		data = data[4:]
	}
	return len(data) == 0
}
