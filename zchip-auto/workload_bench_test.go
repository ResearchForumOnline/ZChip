package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"zchip-code/gguf"
)

// This uses the same service method as Check now and the idle timer.
// First launch and the initial integrity check are outside timing.
func BenchmarkManagedGuideCheck(b *testing.B) {
	old := dataDirOverride
	dataDirOverride = b.TempDir()
	defer func() { dataDirOverride = old }()
	service, err := NewService(DefaultConfig())
	if err != nil || !service.managed {
		b.Fatalf("managed fixture unavailable: %v", err)
	}
	service.finishCheck()
	if service.health.Problem != "" {
		b.Fatal(service.health.Problem)
	}
	b.SetBytes(int64(len(stockMind)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		service.finishCheck()
		if service.health.Problem != "" {
			b.Fatal(service.health.Problem)
		}
	}
}

// A generated GGUF v3 envelope exercises the production file reader,
// every block, the whole-file digest, parity and sidecar validation.
// Optional ZCHIP_BENCH_MODEL is only opened for reading. The recovery
// file always stays in the benchmark's temporary directory.
func BenchmarkModelIntegrity(b *testing.B) {
	dir := b.TempDir()
	path := os.Getenv("ZCHIP_BENCH_MODEL")
	external := path != ""
	if !external {
		mib := 256
		if raw := os.Getenv("ZCHIP_BENCH_MIB"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 1024 {
				b.Fatal("ZCHIP_BENCH_MIB must be between 1 and 1024")
			}
			mib = n
		}
		path = filepath.Join(dir, "probe.gguf")
		f, err := os.Create(path)
		if err != nil {
			b.Fatal(err)
		}
		data := make([]byte, 1<<20)
		for i := range data {
			data[i] = byte((i*107 + i/167) % 251)
		}
		clear(data[:24])
		copy(data, []byte("GGUF\x03"))
		for j := 0; j < mib; j++ {
			data[len(data)-1] = byte(j)
			if _, err = f.Write(data); err != nil {
				b.Fatal(err)
			}
		}
		if err = f.Close(); err != nil {
			b.Fatal(err)
		}
	}
	ctx := context.Background()
	side := filepath.Join(dir, "probe.zcr")
	base, err := gguf.Protect(ctx, path, side, "", true)
	if err != nil || base.Status != "protected" {
		b.Fatalf("setup: %+v %v", base, err)
	}
	data, err := os.ReadFile(side)
	if err != nil {
		b.Fatal(err)
	}
	expected := sha256.Sum256(data)
	b.Logf("bytes %d input %s sidecar %x", base.ModelBytes, base.SHA256, expected)
	b.Run("Verify", func(b *testing.B) {
		b.SetBytes(base.ModelBytes)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			report, err := gguf.Verify(ctx, path, side, base.SHA256, "")
			if err != nil || report.Status != "healthy" || report.ActualSHA256 != base.SHA256 {
				b.Fatalf("%+v %v", report, err)
			}
		}
	})
	b.Run("Protect", func(b *testing.B) {
		b.SetBytes(base.ModelBytes)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			target := filepath.Join(dir, fmt.Sprintf("protect-%d.zcr", i))
			report, err := gguf.Protect(ctx, path, target, base.SHA256, false)
			if err != nil || report.Status != "protected" || report.ActualSHA256 != base.SHA256 {
				b.Fatalf("%+v %v", report, err)
			}
			b.StopTimer()
			saved, err := os.ReadFile(target)
			if err != nil || sha256.Sum256(saved) != expected {
				b.Fatal("sidecar mismatch", err)
			}
			if err = os.Remove(target); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
		}
	})

	if external {
		return
	}
	// Only damage the disposable synthetic input. Check restoration
	// against the original digest after each timed run.
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		b.Fatal(err)
	}
	if _, err = f.WriteAt([]byte{0xff}, 0); err != nil {
		b.Fatal(err)
	}
	if err = f.Close(); err != nil {
		b.Fatal(err)
	}
	b.Run("Repair", func(b *testing.B) {
		b.SetBytes(base.ModelBytes)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			target := filepath.Join(dir, fmt.Sprintf("repair-%d.gguf", i))
			report, err := gguf.Verify(ctx, path, side, base.SHA256, target)
			if err != nil || report.Status != "repaired" || report.DamagedBlocks != 1 || report.SHA256 != base.SHA256 || report.ActualSHA256 == base.SHA256 {
				b.Fatalf("%+v %v", report, err)
			}
			b.StopTimer()
			restored, err := os.Open(target)
			if err != nil {
				b.Fatal(err)
			}
			h := sha256.New()
			if _, err = io.Copy(h, restored); err != nil {
				b.Fatal(err)
			}
			if err = restored.Close(); err != nil {
				b.Fatal(err)
			}
			if fmt.Sprintf("%x", h.Sum(nil)) != base.SHA256 {
				b.Fatal("independent readback mismatch")
			}
			if err = os.Remove(target); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
		}
	})
}
