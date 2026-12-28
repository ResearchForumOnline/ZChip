//go:build windows

package main

import (
	"bytes"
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

func TestTalkProfileDiscovery(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "Portable profile", "TalkToAiCode")
	root := filepath.Join(base, "Other folder")
	config, err := json.Marshal(map[string]string{
		"model_download_root": root, "qwen4_model_root": root, "ignored": base,
	})
	if err != nil {
		t.Fatal(err)
	}
	mockModelFile(t, filepath.Join(home, "config.json"), append([]byte{0xef, 0xbb, 0xbf}, config...))
	names := gguf.ModelNames()
	fit := names[len(names)-1]
	const repo = "SpectraMind-Q-ZChip-GGUF"
	download := mockModelFile(t, filepath.Join(root, "shafire", repo, talkFitRevision, fit), []byte("synthetic fixture"))
	embedded := mockModelFile(t, filepath.Join(home, "models", repo, talkFitRevision, fit), nil)
	for _, unrelated := range []string{
		filepath.Join(base, repo, talkFitRevision, fit),
		filepath.Join(root, "nested", repo, talkFitRevision, fit),
		filepath.Join(root, repo, "unknown revision", fit),
		filepath.Join(home, fit), filepath.Join(root, fit),
	} {
		mockModelFile(t, unrelated, nil)
	}
	t.Setenv("TALKTOAI_CODE_HOME", home)
	paths, err := discoverTalkProfile(context.Background())
	if err != nil || !slices.Equal(paths, []string{embedded, download}) {
		t.Fatalf("unexpected profile matches %v: %v", paths, err)
	}
	// A profile that also appears as a known folder is not counted twice.
	loc := modelLocations{local: filepath.Dir(home), talkHome: home}
	paths, err = discoverAtModelLocations(context.Background(), loc)
	if err != nil || !slices.Equal(paths, []string{embedded, download}) {
		t.Fatalf("duplicate roots %v: %v", paths, err)
	}
	for _, name := range paths {
		items, err := os.ReadDir(filepath.Dir(name))
		if err != nil || len(items) != 1 {
			t.Fatal("discovery created a recovery file", err)
		}
	}
}

func TestTalkProfileRefusals(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "TalkToAiCode")
	settings := mockModelFile(t, filepath.Join(home, "config.json"), []byte("{}"))
	name := gguf.ModelNames()[0]
	existing := mockModelFile(t, filepath.Join(home, "models", "Muse-Q-ZChip-Glimmer-1.5-30B-GGUF", strings.Repeat("a", 40), name), nil)
	bad := []string{"", "relative", "C:", "C:\\", "\\\\host\\share", home + "\\..\\TalkToAiCode",
		home + "\\.", home + "\\", home + ":stream", home + " ", settings, filepath.Join(base, "missing")}
	link := filepath.Join(base, "linked")
	if os.Symlink(home, link) == nil {
		bad = append(bad, link)
	}
	for _, profile := range bad {
		t.Setenv("TALKTOAI_CODE_HOME", profile)
		if paths, err := discoverTalkProfile(context.Background()); err == nil || len(paths) != 0 {
			t.Fatalf("invalid profile accepted: %q", profile)
		}
	}
	t.Setenv("TALKTOAI_CODE_HOME", home)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := discoverTalkProfile(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled discovery ignored cancellation", err)
	}
	// A bad override must not disable normal desktop discovery.
	paths, err := discoverAtModelLocations(context.Background(), modelLocations{local: base, talkHome: "relative"})
	if !errors.Is(err, errModelRoots) || !slices.Equal(paths, []string{existing}) {
		t.Fatal("invalid override disrupted ordinary discovery", paths, err)
	}
	// A linked settings file is never followed, even with an explicit profile.
	if err := os.Link(settings, filepath.Join(base, "alias")); err != nil {
		t.Fatal(err)
	}
	if paths, err := discoverTalkProfile(context.Background()); !errors.Is(err, errModelRoots) || !slices.Equal(paths, []string{existing}) {
		t.Fatal("linked settings were not refused", paths, err)
	}
}

func TestTalkProfileReport(t *testing.T) {
	root := filepath.Join(t.TempDir(), "private-profile")
	t.Setenv("TALKTOAI_CODE_HOME", root)
	settings := mockModelFile(t, filepath.Join(root, "config.json"), []byte("{\"ignored\":\"private-setting\"}"))
	name := gguf.ModelNames()[0]
	expected, _, _ := gguf.KnownModel(name)
	path := mockModelFile(t, filepath.Join(root, "models", "Muse-Q-ZChip-Glimmer-1.5-30B-GGUF", strings.Repeat("c", 40), name), []byte("123"))
	var stdout, stderr bytes.Buffer
	run := func(code int, args ...string) string {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		if got := cmdTalkModels(context.Background(), args, &stdout, &stderr); got != code {
			t.Fatalf("expected %d got %d: %s", code, got, stderr.String())
		}
		if strings.Contains(stdout.String()+stderr.String(), "private-") {
			t.Fatal("report exposed profile or settings")
		}
		return stdout.String()
	}
	text := run(0)
	if !strings.Contains(text, "bytes short") || !strings.Contains(text, "not read or verified") {
		t.Fatal(text)
	}
	var report talkModelReport
	if err := json.Unmarshal([]byte(run(0, "--json")), &report); err != nil || !report.Complete || report.Verified ||
		!slices.Equal(report.Models, []talkModelSize{{Name: name, Bytes: 3, Expected: expected, Status: "short"}}) {
		t.Fatal(report, err)
	}
	checkModelBytes(t, path, []byte("123"))
	checkModelAbsent(t, path+".zcr", path+".recovered.gguf")
	// An invalid override must flag incomplete discovery without losing
	// safe matches, leaking the config or treating them as trusted.
	mockModelFile(t, settings, []byte("{\"model_download_root\":\"private-invalid\"}"))
	if err := json.Unmarshal([]byte(run(1, "--json")), &report); err != nil || report.Complete || report.Verified || len(report.Models) != 1 {
		t.Fatal(report, err)
	}
	if err := os.Link(path, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := talkModelBytes(path); err == nil {
		t.Fatal("read a file linked after discovery")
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
