package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"testing"
)

func TestTalkModelStatus(t *testing.T) {
	const expected = 60248942976
	for delta, want := range map[int64]string{-1: "short", 0: "size_match", 1: "oversized"} {
		if got := modelSizeStatus(expected+delta, expected); got != want {
			t.Fatalf("size difference %d: got %s, want %s", delta, got, want)
		}
	}
}

func TestTalkModelCommandErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	for _, args := range [][]string{{"unknown"}, {"--json", "folder"}, {"--json", "--json"}} {
		if code := cmdTalkModels(context.Background(), args, &stdout, &stderr); code != 2 || stdout.Len() != 0 {
			t.Fatalf("unexpected arguments accepted: %q", args)
		}
	}
	t.Setenv("TALKTOAI_CODE_HOME", "")
	stderr.Reset()
	if code := cmdTalkModels(context.Background(), []string{"--json"}, &stdout, &stderr); code != 1 || stderr.Len() == 0 {
		t.Fatal("missing profile marked complete")
	}
	var result talkModelReport
	if json.Unmarshal(stdout.Bytes(), &result) != nil || result.Complete || result.Verified || result.Models == nil || len(result.Models) != 0 {
		t.Fatal("missing profile report", stdout.String())
	}
}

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
