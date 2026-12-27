package gguf

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"runtime"
	"testing"
)

func TestWholeDigestOrderAndFallback(t *testing.T) {
	previous := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(previous)
	if small := newWholeDigest(parallelBytes - 1); small.work != nil {
		small.stop()
		t.Fatal("unexpected worker for small file")
	}

	background := newWholeDigest(parallelBytes)
	defer background.stop()
	second := newWholeDigest(parallelBytes)
	defer second.stop()
	if background.work == nil || second.work != nil {
		t.Fatal("at most one worker per process")
	}
	// Reuse the actual input buffer immediately after add. A retained
	// reference would race, produce the wrong digest or both.
	reference := sha256.New()
	src := make([]byte, chunkBytes*2+47)
	for i, n := range []int{0, 1, chunkBytes - 1, 1, block - 1, block, block + 1, 2*chunkBytes + 47, 13} {
		for j := range src[:n] {
			src[j] = byte((i+1)*73 + j*11)
		}
		reference.Write(src[:n])
		background.add(src[:n])
		second.add(src[:n])
		clear(src)
	}
	want := reference.Sum(nil)
	for _, d := range []*wholeDigest{background, second} {
		if !bytes.Equal(d.sum(), want) || !bytes.Equal(d.sum(), want) {
			t.Fatal("ordered digest mismatch")
		}
	}
	runtime.GOMAXPROCS(1)
	one := newWholeDigest(parallelBytes)
	defer one.stop()
	if one.work != nil {
		t.Fatal("unexpected worker with one CPU")
	}
}

func TestWholeDigestStopAndReuse(t *testing.T) {
	previous := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(previous)
	for i := 0; i < 8; i++ {
		d := newWholeDigest(parallelBytes)
		if d.work == nil {
			t.Fatal("worker was not returned")
		}
		d.add(make([]byte, chunkBytes+i))
		d.stop()
		d.stop()
		select {
		case <-d.done:
		default:
			t.Fatal("worker outlived scan")
		}
	}
}

func TestLargeDigestRecoveryAndCancellation(t *testing.T) {
	previous := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(previous)
	path, side, data := fixture(t, parallelBytes+37)
	pin := hash(data)
	data[0] ^= 1
	data[block+3] ^= 2
	save(t, path, data[:len(data)-13])
	out := path + ".new"
	for _, phase := range []string{"check", "repair"} {
		ctx, cancel := context.WithCancel(context.Background())
		progress := WithProgress(ctx, func(step string, n, _ int64) {
			if step == phase && n > 2*chunkBytes {
				cancel()
			}
		})
		_, err := Verify(progress, path, side, pin, out)
		cancel()
		if !errors.Is(err, context.Canceled) || len(wholeSlot) != 0 {
			t.Fatalf("%s cancellation: %v", phase, err)
		}
		absent(t, out)
	}
	got, err := Verify(context.Background(), path, side, pin, out)
	if err != nil || got.Status != "repaired" || got.DamagedBlocks != 3 || got.ActualSHA256 != hash(data[:len(data)-13]) || len(wholeSlot) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if hash(read(t, out)) != pin {
		t.Fatal("wrong output")
	}
	if stat, err := os.Stat(path); err != nil || stat.Size() != int64(len(data)-13) {
		t.Fatal("input replaced")
	}
}
