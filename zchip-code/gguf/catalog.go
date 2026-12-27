package gguf

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The two public December GGUF release manifests are compiled into the
// program. Never fetch a digest or trust a checksum next to a download.
// The name selects a candidate only. Protect still hashes every byte.
type release struct {
	bytes int64
	hash  string
}

var releases = map[string]release{
	"Muse-Q-ZChip-Glimmer-1.5-30B-IQ3_S.gguf":  {13613159616, "6414860e40c1098781f8bd5bf8d193b01aba77336280ee6699279327b9956385"},
	"Muse-Q-ZChip-Glimmer-1.5-30B-IQ4_XS.gguf": {16379449856, "bc8d63fa7cb6e86b4a3055389edc1715a21ae0ca1d02550e2d575145d8474b95"},
	"Muse-Q-ZChip-Glimmer-1.5-30B-Q2_K.gguf":   {12039198688, "b97f234ddcb26df4d55b446e3e8d1f4898379d1c277b5615861c01811486b5c5"},
	"Muse-Q-ZChip-Glimmer-1.5-30B-Q3_K_M.gguf": {15149646816, "69f9aefb5c55a67ef049627b6a4d8adbe8a8ac7087df25a58a892643a69ad55c"},
	"Muse-Q-ZChip-Glimmer-1.5-30B-Q4_K_M.gguf": {18159596512, "19752c7553ed37d77a17317c1a9cad7b85481215415be1fb7cefe9c3a5f2daf8"},
	"Muse-Q-ZChip-Glimmer-1.5-30B-Q5_K_M.gguf": {20769174336, "c6abc3f5d4e55397126e7fd656a81510ba6922d0b52d548f5ee25ddfee695126"},
	"Muse-Q-ZChip-Glimmer-1.5-30B-Q6_K.gguf":   {24087327456, "5ff82ec73861912de6d86cdecf5156c20918551305d2986ff6d5b06f2d596864"},
	"Muse-Q-ZChip-Glimmer-1.5-30B-Q8_0.gguf":   {30264820736, "e58ab282606dffb7f3ca85f0cccdf9e793c72bcf23d898c53f77777fd9ae8805"},
	"SpectraMind-Q-ZChip-Fit3-Q8_0.gguf":       {60248942976, "03200100214be962e3af227ccbb8998c5811e57c6ce56e12f580ee6f684eb96c"},
	"SpectraMind-Q-ZChip-Fit3-UD-IQ3_S.gguf":   {30130932032, "75bba0741abaccc7b28513815943cce13413792bbaf8ab43ef89161b577075bb"},
	"SpectraMind-Q-ZChip-Fit3-UD-IQ4_XS.gguf":  {32292252288, "4e67b29cda7ad58977a4bc2708cce293f8443e9758e5112d37dec6bbf189dcbd"},
	"SpectraMind-Q-ZChip-Fit3-UD-Q2_K_XL.gguf": {27937507968, "8fb5fb077d3e89c4abf5f30d660d691fa4815531498af581f26e5aaefd636e7c"},
	"SpectraMind-Q-ZChip-Fit3-UD-Q3_K_XL.gguf": {31136713344, "a9d68021a84e0ddb6b807e67f246de203a2cdff67daca64205839a67a04766b3"},
	"SpectraMind-Q-ZChip-Fit3-UD-Q4_K_M.gguf":  {35440298624, "a9413ab7d3b6cefa11237c5bc9a1222ae7c3876b9bb4858c66c76d9382f25c5c"},
	"SpectraMind-Q-ZChip-Fit3-UD-Q5_K_M.gguf":  {42633878656, "30bbc4a4d316cc5d2036a5da4bbe687e2f188c2675ccc92904c66291b7098e6f"},
	"SpectraMind-Q-ZChip-Fit3-UD-Q6_K.gguf":    {51203181184, "1db138398dec909db8f7df3a8baac2af1e965f0e29d85d1371dd4ecca8dc26e7"},
}

// ModelNames lists only the exact release names known to this build.
func ModelNames() []string {
	names := make([]string, 0, len(releases))
	for name := range releases {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// KnownModel returns the pinned release length and SHA-256. A filename
// selects a reference. Only a full check can verify the actual contents.
func KnownModel(path string) (int64, string, bool) {
	r, ok := known(path)
	return r.bytes, r.hash, ok
}

// CanStage checks the space for a private record or full output while
// retaining a reserve for other applications. The writer checks again.
func CanStage(path string, n int64, record bool, reserve int64) error {
	l, err := plan(n)
	if err != nil {
		return err
	}
	if reserve < 0 || reserve > maxBytes {
		return errors.New("invalid space reserve")
	}
	if record {
		n = l.bytes()
	}
	return spaceFor(path, n+reserve, available)
}

func known(path string) (release, bool) {
	name := filepath.Base(path)
	if r, ok := releases[name]; ok {
		return r, true
	}
	// Accommodate Windows case changes, but never punctuation, prefixes or
	// Unicode lookalikes. Every name in these releases is ASCII.
	for i := 0; i < len(name); i++ {
		if name[i] >= 128 {
			return release{}, false
		}
	}
	for key, r := range releases {
		if strings.EqualFold(name, key) {
			return r, true
		}
	}
	return release{}, false
}

// Auto protects a trusted download on the first run and checks it on
// later runs. A new copy is published only after a full successful repair.
func Auto(ctx context.Context, path, side, pin string) (Report, error) {
	return autoWith(ctx, path, side, pin, known)
}

func autoWith(ctx context.Context, path, side, pin string, lookup func(string) (release, bool)) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	var expected int64
	if pin == "" {
		v, ok := lookup(path)
		if !ok {
			return Report{}, errors.New("unrecognised model name. Keep the original Fit 3 or Muse Q ZChip filename, or use zchip-code gguf auto -sha256 HEX with a trusted checksum")
		}
		pin, expected = v.hash, v.bytes
	}
	if pin == "" || validatePin(pin) != nil {
		return Report{}, errors.New("auto needs a trusted 64-digit SHA-256")
	}
	if side == "" {
		side = path + ".zcr"
	}
	if _, err := os.Lstat(side); errors.Is(err, os.ErrNotExist) {
		if expected != 0 {
			info, err := os.Lstat(path)
			if err != nil {
				return Report{}, err
			}
			if !info.Mode().IsRegular() || info.Size() != expected {
				return Report{}, fmt.Errorf("expected a complete regular model of %d bytes for first protection. Check the download", expected)
			}
		}
		return Protect(ctx, path, side, pin, false)
	} else if err != nil {
		return Report{}, err
	}
	return Verify(ctx, path, side, pin, path+".recovered.gguf")
}
