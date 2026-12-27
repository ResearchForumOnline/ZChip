package main

import (
	"context"
	"errors"
	"runtime"
	"testing"
)

func TestBackgroundModelsCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p, err := discoverModelPaths(ctx); !errors.Is(err, context.Canceled) || len(p) != 0 {
		t.Fatalf("cancelled discovery: %v", err)
	}
	if err := diskCheckAllowed(ctx, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled guard: %v", err)
	}
	if runtime.GOOS != "windows" {
		ctx = context.Background()
		if p, err := discoverModelPaths(ctx); p != nil || err != nil {
			t.Fatal("background discovery outside Windows")
		}
		if diskCheckAllowed(ctx, "") == nil || ensureLocalPath("") == nil {
			t.Fatal("automatic check enabled outside Windows")
		}
	}
}
