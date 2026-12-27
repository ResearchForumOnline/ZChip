package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Literal V14 vectors from ZMath-Code/data/vocabulary.csv (Shafaet Brady
// Hussain, Quantum Seal V, CC BY 4.0, doi:10.5281/zenodo.25464668).
// ZMath's machine.go pack uses the row value & 31. The ZCMIND14 format
// uses row value + 16. Neither column comes from the Go table under test.
var signedV14Golden = [...]struct {
	value       int
	zmath, mind uint16
}{
	{-16, 15882, 3629}, {-15, 9114, 7257}, {-14, 11602, 6325}, {-13, 10806, 4461},
	{-12, 14726, 733}, {-11, 12382, 1465}, {-10, 13490, 2929}, {-9, 9926, 5857},
	{-8, 10525, 6458}, {-7, 13453, 2894}, {-6, 14917, 4002}, {-5, 15649, 1658},
	{-4, 11921, 5578}, {-3, 10057, 4782}, {-2, 9125, 7270}, {-1, 12753, 502},
	{0, 3629, 15882}, {1, 7257, 9114}, {2, 6325, 11602}, {3, 4461, 10806},
	{4, 733, 14726}, {5, 1465, 12382}, {6, 2929, 13490}, {7, 5857, 9926},
	{8, 6458, 10525}, {9, 2894, 13453}, {10, 4002, 14917}, {11, 1658, 15649},
	{12, 5578, 11921}, {13, 4782, 10057}, {14, 7270, 9125}, {15, 502, 12753},
}

func TestSignedV14Golden(t *testing.T) {
	for _, tc := range signedV14Golden {
		if got, ok := FromZMathWord(tc.zmath); !ok || got != tc.mind {
			t.Fatalf("FromZMathWord(%d) = %d, %t, want %d for %d", tc.zmath, got, ok, tc.mind, tc.value)
		}
		if got, ok := ToZMathWord(tc.mind); !ok || got != tc.zmath {
			t.Fatalf("ToZMathWord(%d) = %d, %t, want %d for %d", tc.mind, got, ok, tc.zmath, tc.value)
		}
		if got, ok := Pack5(tc.value); !ok || got != tc.mind {
			t.Fatalf("legacy Pack5(%d) = %d, %t", tc.value, got, ok)
		}
		if got, ok := Unpack5(tc.mind); !ok || got != tc.value {
			t.Fatalf("legacy Unpack5(%d) = %d, %t", tc.mind, got, ok)
		}
	}
	for _, value := range []int{-17, 16} {
		if _, ok := Pack5(value); ok {
			t.Fatalf("Pack5 accepted %d", value)
		}
	}
}

func TestSignedV14Strict(t *testing.T) {
	// Include recoverable neighbours, F'-524 and words with high bits set.
	// Neither direction should try to guess what an invalid input meant.
	var valid [1 << 16]bool
	for _, tc := range signedV14Golden {
		valid[tc.zmath] = true
	}
	for raw, ok := range valid {
		if ok {
			continue
		}
		w := uint16(raw)
		if got, accepted := FromZMathWord(w); accepted || got != 0 {
			t.Fatalf("FromZMathWord(%d) = %d, %t", w, got, accepted)
		}
		if got, accepted := ToZMathWord(w); accepted || got != 0 {
			t.Fatalf("ToZMathWord(%d) = %d, %t", w, got, accepted)
		}
	}
}

func TestSignedV14MindDot(t *testing.T) {
	// -16, -7, -1, 0, 1, 9, 15 in ZMath order. An asymmetric dot catches
	// mixing conventions even when the source words all pass validation.
	words := []uint16{15882, 13453, 12753, 3629, 7257, 2894, 502}
	for i, word := range words {
		converted, ok := FromZMathWord(word)
		if !ok {
			t.Fatalf("ZMath word %d rejected", word)
		}
		words[i] = converted
	}
	packed := PackWords(words)
	if !bytes.Equal(packed, []byte{45, 142, 211, 98, 31, 40, 248, 154, 99, 35, 29, 29, 3}) {
		t.Fatalf("unexpected packed ZCMIND14 bytes %x", packed)
	}
	// A legacy format-1 header, one float32 scale of 0.5 and seven words
	// exercise both the four-word fast path and the three-word tail.
	const header = `{"format":1,"tensors":[{"name":"w","shape":[1,7],"rows":1,"count":7}]}`
	data := append([]byte("ZCMIND14"), byte(len(header)), 0, 0, 0)
	data = append(data, header...)
	data = append(data, 0, 0, 0, 63)
	data = append(data, packed...)
	path := filepath.Join(t.TempDir(), "model.v14")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	model, status, err := LoadAgentWeights(path)
	if err != nil || model == nil || status.Mode != ModeModel || model.Status != status || status.Valid != 7 {
		t.Fatalf("model load: %+v, error %v", status, err)
	}
	var dot float32
	for i, v := range []float32{2, 3, 4, 5, 6, 7, -5} {
		dot += v * model.Values["w"][i]
	}
	if dot != -31.5 {
		t.Fatalf("converted dot = %g, want -31.5", dot)
	}
	raw, err := json.Marshal(status)
	if err != nil || !bytes.Contains(raw, []byte(`"signed_mapping":"zchip-offset16"`)) {
		t.Fatalf("missing model mapping: %s, error %v", raw, err)
	}

	// A late rejection must omit the mapping even after decoding every word.
	if err := os.WriteFile(path, append(data, 0), 0600); err != nil {
		t.Fatal(err)
	}
	model, status, err = LoadAgentWeights(path)
	if err != nil || model != nil || status.Mode != ModeRuleFallback {
		t.Fatalf("invalid model accepted: %+v, error %v", status, err)
	}
	raw, err = json.Marshal(status)
	if err != nil || bytes.Contains(raw, []byte(`"signed_mapping"`)) {
		t.Fatalf("unexpected fallback mapping: %s, error %v", raw, err)
	}
}
