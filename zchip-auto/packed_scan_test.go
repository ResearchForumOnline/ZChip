package main

import (
	"bytes"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// The scalar path is deliberately kept separate from the packed scanner.
// Exercise both codebooks, every word, each of the four bit alignments,
// strict matches, all recoverable payloads, and the no-candidate case.
func TestPackedScanExhaustive(t *testing.T) {
	for cb, book := range codebookTables {
		var totals [3]int
		for w := range packedStates[cb] {
			state := packedStates[cb][w]
			switch {
			case ValidFor(cb, uint16(w)):
				if state != 0 {
					t.Fatalf("strict match misclassified: book %d word %d", cb, w)
				}
				totals[0]++
			case state == packedReject:
				if RecoverFor(cb, uint16(w)) != -1 {
					t.Fatalf("wrong rejection: book %d word %d", cb, w)
				}
				totals[2]++
			default:
				if state == 0 || RecoverFor(cb, uint16(w)) != int(state)-1 {
					t.Fatalf("wrong recovery: book %d word %d", cb, w)
				}
				totals[1]++
			}
		}
		if totals != [3]int{32, 3360, 12992} {
			t.Fatalf("book %d counts %v", cb, totals)
		}
		for lane := 0; lane < 4; lane++ {
			words := make([]uint16, 4*(1<<14))
			assign := make([]uint8, len(words))
			for i := range words {
				words[i] = book[i%32]
				assign[i] = uint8(cb)
			}
			for w := 0; w < 1<<14; w++ {
				words[4*w+lane] = uint16(w)
			}
			layout := packedLayout{rows: []int{len(words)}, roles: []byte{byte(cb)}}
			comparePackedScan(t, words, assign, layout)
		}
	}
}

func comparePackedScan(t *testing.T, words []uint16, assign []uint8, layout packedLayout) {
	t.Helper()
	data := PackWords(words)
	before := bytes.Clone(data)
	plain, err := UnpackWords(data, len(words))
	if err != nil {
		t.Fatal(err)
	}
	want := ScrubWordsAssigned(plain, assign)
	if got := layout.scan(data, len(words), nil); got != want {
		t.Fatalf("read-only counts %+v, want %+v", got, want)
	}
	repaired := bytes.Clone(data)
	if got := layout.scan(data, len(words), repaired); got != want {
		t.Fatalf("repair counts %+v, want %+v", got, want)
	}
	if !bytes.Equal(repaired, PackWords(plain)) {
		t.Fatal("packed repair differs from the scalar result")
	}
	if !bytes.Equal(data, before) {
		t.Fatal("modified source stream")
	}
}

func TestPackedScanRandomRows(t *testing.T) {
	rng := rand.New(rand.NewSource(314159))
	for trial := 0; trial < 400; trial++ {
		rows := make([]int, 1+rng.Intn(32))
		roles := make([]byte, (len(rows)+7)/8)
		var words []uint16
		var assign []uint8
		for r := range rows {
			rows[r] = rng.Intn(33)
			cb := rng.Intn(2)
			roles[r/8] |= byte(cb) << (r % 8)
			for j := 0; j < rows[r]; j++ {
				w := CodewordFor(cb, rng.Intn(32))
				switch trial % 4 {
				case 1:
					w ^= 1 << rng.Intn(14)
				case 2:
					w = uint16(rng.Intn(1 << 14))
				case 3:
					if rng.Intn(8) == 0 {
						w ^= 3
					}
				}
				words = append(words, w)
				assign = append(assign, uint8(cb))
			}
		}
		comparePackedScan(t, words, assign, packedLayout{rows: rows, roles: roles})
	}
}

func TestScanPackedV14Boundaries(t *testing.T) {
	for n := 0; n <= 65; n++ {
		words := make([]uint16, n)
		for i := range words {
			words[i] = Codewords[i%32] ^ uint16(i%9)
		}
		data := PackWords(words)
		before := bytes.Clone(data)
		got, err := ScanPackedV14(data, n)
		if err != nil || got != ScrubWords(words) || !bytes.Equal(data, before) {
			t.Fatalf("n=%d got %+v (%v)", n, got, err)
		}
	}
	for _, n := range []int{-1, 0, 2, math.MaxInt} {
		if _, err := ScanPackedV14([]byte{1, 0}, n); err == nil {
			t.Fatalf("accepted count %d", n)
		}
	}
	if _, err := ScanPackedV14([]byte{1, 0x80}, 1); err == nil {
		t.Fatal("accepted nonzero padding")
	}
}

func TestScanPackedV14NoAllocations(t *testing.T) {
	data := PackWords(Codewords[:])
	if allocs := testing.AllocsPerRun(100, func() {
		c, err := ScanPackedV14(data, len(Codewords))
		if err != nil || c.Valid != 32 {
			t.Fatal("invalid clean scan")
		}
	}); allocs != 0 {
		t.Fatalf("%.1f allocations per scan", allocs)
	}
}

func TestPackedRepairMixedRowsOnDisk(t *testing.T) {
	rows := []int{1, 0, 32, 17, 45, 0, 12, 1024, 17}
	roles := []byte{0b10100100, 1}
	var words []uint16
	for i, n := range rows {
		cb := int(roles[i/8] >> (i % 8) & 1)
		for j := 0; j < n; j++ {
			words = append(words, CodewordFor(cb, j%32))
		}
	}
	clean := PackWords(words)
	for _, i := range []int{0, 2, 14, 15, 16, 17, 31, 32, 54, 99, len(words) - 1} {
		words[i] ^= 0x2001
	}
	damaged := PackWords(words)
	path := vaultFixture(t, damaged)
	c, err := ScrubPackedFileV2(path, len(words), rows, roles)
	if err != nil || c.Recovered != 11 || c.Detected != 11 || c.Rejected != 0 || c.Files != 1 || c.Bytes != int64(len(clean)) {
		t.Fatalf("mixed repair returned %+v (%v)", c, err)
	}
	backups, err := filepath.Glob(path + ".bak-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups %v (%v)", backups, err)
	}
	requireVaultBytes(t, backups[0], damaged)
	requireVaultBytes(t, path, clean)
	words[1080] ^= 7
	reject := PackWords(words)
	path = vaultFixture(t, reject)
	c, err = ScrubPackedFileV2(path, len(words), rows, roles)
	if err != nil || c.Recovered != 11 || c.Rejected != 1 {
		t.Fatalf("rejected file returned %+v (%v)", c, err)
	}
	requireVaultBytes(t, path, reject)
	requireVaultEntries(t, path, 1)
}

func TestPackedAgentScanTensorBoundaries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.v14")
	tensors := []fixtureTensor{
		{name: "first", shape: []int{1, 5}, scales: []float32{1}, ints: []int8{-1, -2, -3, -4, -5}},
		{name: "second", shape: []int{1, 7}, scales: []float32{1}, ints: []int8{0, 1, 2, 3, 4, 5, 6}},
	}
	if err := WriteAgentWeights(path, tensors); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Damage a word in the second tensor, then truncate its last byte.
	data[len(data)-13] ^= 3
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := ScrubAgentWeights(path)
	if err != nil || c.Valid != 11 || c.Recovered != 1 || c.ByCodebook[CodebookV14].Recovered != 1 {
		t.Fatalf("agent scan returned %+v (%v)", c, err)
	}
	requireVaultBytes(t, path, data)
	if err := os.WriteFile(path, data[:len(data)-1], 0600); err != nil {
		t.Fatal(err)
	}
	c, err = ScrubAgentWeights(path)
	if err == nil || c.Valid != 5 || c.ByCodebook[CodebookV14].Valid != 5 {
		t.Fatalf("partial agent scan returned %+v (%v)", c, err)
	}
}

// Both paths scan the identical in-memory 7 MB clean stream and return
// the same counters. Input construction, file I/O and repairs are excluded.
func BenchmarkPackedScan(b *testing.B) {
	const n = 4_000_000
	rng := rand.New(rand.NewSource(42))
	words := make([]uint16, n)
	for i := range words {
		words[i] = Codewords[rng.Intn(32)]
	}
	data := PackWords(words)
	b.Run("UnpackAndScrub", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			plain, err := UnpackWords(data, n)
			if err != nil || ScrubWords(plain).Valid != n {
				b.Fatal("invalid scalar scan")
			}
		}
	})
	b.Run("DirectPacked", func(b *testing.B) {
		b.SetBytes(int64(len(data)))
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			c, err := ScanPackedV14(data, n)
			if err != nil || c.Valid != n {
				b.Fatal("invalid packed scan")
			}
		}
	})
}
