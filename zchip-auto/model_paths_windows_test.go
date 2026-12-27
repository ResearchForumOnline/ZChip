//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"zchip-code/gguf"
)

func mockModelFile(t *testing.T, path string, body []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestModelDriveSyntax(t *testing.T) {
	for _, s := range []string{"", "X:", "X:relative", "\\\\host\\share", "\\\\?\\X:\\dir", "\\\\.\\X:", "/root", "X:/dir",
		"X:\\..\\escape", "X:\\d\\.\\w", "X:\\d\\..\\w", "X:\\a.\\w", "X:\\a \\w", "X:\\a::stream",
		"X:\\a\\nul", "X:\\dir\\\\f", "X:\\aux.txt", "X:\\con .txt", "X:\\LPT¹.txt", "X:\\COM9.foo", "X:\\a\x00b", "X:\\a*", "X:\\" + strings.Repeat("d\\", 55) + "end"} {
		if _, err := modelDrive(s); err == nil {
			t.Fatalf("unsafe path accepted %q", s)
		}
	}
	for _, path := range []string{"X:\\", "x:\\Local Folder\\path.gguf", "X:\\模型\\中文"} {
		if _, err := modelDrive(path); err != nil {
			t.Fatal(path, err)
		}
	}
}

func TestModelRetryRecord(t *testing.T) {
	const head = "<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='disk'/><EventID Qualifiers='32772'>153</EventID></System><EventData><Data>device</Data><Data>location</Data>"
	const tail = "</EventData></Event>"
	for _, bad := range []string{"", head + tail, head + "<Data>-1</Data>" + tail, head + "<Data>4294967296</Data>" + tail,
		head + "<Data>disk 1</Data>" + tail, strings.Replace(head, "153", "155", 1) + "<Data>1</Data>" + tail,
		strings.Replace(head, "disk", "other", 1) + "<Data>1</Data>" + tail} {
		if _, err := retryDiskNumber(bad); err == nil {
			t.Fatal("invalid disk event accepted")
		}
	}
	if n, err := retryDiskNumber(head + "<Data>12</Data><Data>1</Data>" + tail); err != nil || n != 12 {
		t.Fatalf("disk=%d err=%v", n, err)
	}
	if !strings.Contains(retryQuery, "EventID=153") || !strings.Contains(retryQuery, "86400000") {
		t.Fatal("wrong event filter")
	}
}

func TestModelDiscoverySynthetic(t *testing.T) {
	base := t.TempDir()
	loc := modelLocations{downloads: filepath.Join(base, "downloads"), local: filepath.Join(base, "app"), home: filepath.Join(base, "home")}
	names := gguf.ModelNames()
	if len(names) != 16 {
		t.Fatal("check model allowlist")
	}
	var expected []string
	add := func(path string) { expected = append(expected, mockModelFile(t, path, []byte("synthetic"))) }
	for _, name := range names {
		add(filepath.Join(loc.downloads, name))
	}
	for _, bad := range []string{"hidden\\unchecked.gguf", "hidden\\" + names[0], "prefix-" + names[0], names[0] + ".zcr", names[0] + ".recovered.gguf"} {
		mockModelFile(t, filepath.Join(loc.downloads, bad), nil)
	}
	studio := filepath.Join(loc.local, "TalkToAiCode")
	custom := filepath.Join(base, "custom")
	other := filepath.Join(base, "other")
	config, _ := json.Marshal(map[string]string{"model_download_root": custom, "qwen4_model_root": other, "ignored": base})
	mockModelFile(t, filepath.Join(studio, "config.json"), config)
	const fit = "SpectraMind-Q-ZChip-GGUF"
	const muse = "Muse-Q-ZChip-Glimmer-1.5-30B-GGUF"
	qName := names[len(names)-1]
	add(filepath.Join(studio, "models", "shafire", fit, talkFitRevision, qName))
	add(filepath.Join(custom, "shafire", muse, strings.Repeat("a", 40), names[0]))
	add(filepath.Join(other, fit, strings.Repeat("b", 40), qName))
	mockModelFile(t, filepath.Join(custom, "shafire", muse, "other", names[0]), nil)
	mockModelFile(t, filepath.Join(custom, "unknown", muse, strings.Repeat("c", 40), names[0]), nil)
	mockModelFile(t, filepath.Join(base, "shafire", fit, talkFitRevision, qName), nil)
	for _, file := range ollamaModelNames() {
		add(filepath.Join(loc.home, ".ollama", "models", "blobs", file))
	}
	mockModelFile(t, filepath.Join(loc.home, ".ollama", "models", "blobs", "sha256-"+strings.Repeat("0", 64)), nil)
	actual, err := discoverAtModelLocations(context.Background(), loc)
	slices.Sort(expected)
	slices.Sort(actual)
	if err != nil || !slices.Equal(actual, expected) {
		t.Fatalf("expected %d got %d: %v\n%v", len(expected), len(actual), err, actual)
	}
	loc = modelLocations{ollama: filepath.Join(base, "new-ollama"), home: loc.home}
	only := mockModelFile(t, filepath.Join(loc.ollama, "blobs", ollamaModelNames()[0]), nil)
	if paths, err := discoverAtModelLocations(context.Background(), loc); err != nil || !slices.Equal(paths, []string{only}) {
		t.Fatal(paths, err)
	}
}

func TestModelGuardSynthetic(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := mockModelFile(t, filepath.Join(dir, gguf.ModelNames()[0]), nil)
	number := func(root string) (uint32, error) {
		if root != filepath.VolumeName(path)+"\\" {
			t.Fatal(root)
		}
		return 7, nil
	}
	history := func(_ context.Context, n uint32) error {
		if n != 7 {
			t.Fatal(n)
		}
		return nil
	}
	if err := checkModelDisk(ctx, path, number, history); err != nil {
		t.Fatal(err)
	}
	if err := checkModelDisk(ctx, path, number, func(context.Context, uint32) error { return errModelRetry }); !errors.Is(err, errModelRetry) {
		t.Fatal(err)
	}
	if err := checkModelDisk(ctx, path, number, func(context.Context, uint32) error { return errModelHistory }); !errors.Is(err, errModelHistory) {
		t.Fatal(err)
	}
	if err := checkModelDisk(ctx, path, func(string) (uint32, error) { return 0, errModelDisk }, history); !errors.Is(err, errModelDisk) {
		t.Fatal(err)
	}
	if err := checkModelDisk(ctx, filepath.Join(dir, "unknown.gguf"), number, history); err == nil {
		t.Fatal("unknown model accepted")
	}
	if err := os.Mkdir(path+".recovered.gguf", 0700); err != nil {
		t.Fatal(err)
	}
	if err := checkModelDisk(ctx, path, number, history); err == nil {
		t.Fatal("directory as destination accepted")
	}
	file := mockModelFile(t, filepath.Join(dir, "target"), nil)
	if err := os.Link(file, path+".zcr"); err != nil {
		t.Fatal(err)
	}
	if ensureLocalPath(path+".zcr") == nil || ensureLocalPath(file) == nil {
		t.Fatal("hard link allowed")
	}
	if err := os.Symlink(dir, filepath.Join(dir, "linked")); err == nil {
		if ensureLocalPath(filepath.Join(dir, "linked", filepath.Base(path))) == nil {
			t.Fatal("reparse ancestor followed")
		}
	}
}

func TestModelMetadataNative(t *testing.T) {
	// Query metadata for the disposable test volume only. A legitimate
	// retry, virtual volume or inaccessible event log must postpone work.
	path := mockModelFile(t, filepath.Join(t.TempDir(), gguf.ModelNames()[0]), nil)
	if err := ensureLocalPath(path); err != nil {
		t.Fatal(err)
	}
	err := diskCheckAllowed(context.Background(), path)
	switch err {
	case nil:
		t.Log("native single-volume and Windows history checks passed")
	case errModelRetry, errModelDisk, errModelHistory:
		t.Log("native guard postponed:", err)
	default:
		t.Fatal(err)
	}
}

func TestModelConfigBoundaries(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "config.json")
	for _, body := range [][]byte{[]byte("{"), make([]byte, (1<<20)+1), []byte("{\"model_download_root\":\"\\\\\\\\server\\\\share\"}"), []byte("{\"qwen4_model_root\":\"X:\\\\parent\\\\..\\\\other\"}")} {
		mockModelFile(t, config, body)
		dirs, err := talkModelRoots(root)
		if err == nil || len(dirs) != 1 || dirs[0] != filepath.Join(root, "models") {
			t.Fatal("unsafe root accepted")
		}
	}
	// Limit a malicious or overfilled revision folder without enumerating
	// anything above that exact repository directory.
	repo := filepath.Join(root, "SpectraMind-Q-ZChip-GGUF")
	for i := 0; i < 34; i++ {
		mockModelFile(t, filepath.Join(repo, "other"+strings.Repeat("x", i)), nil)
	}
	revs, err := modelRevisions(repo)
	if err == nil || !slices.Equal(revs, []string{talkFitRevision}) {
		t.Fatal("unexpected revision scan", revs, err)
	}
}
