package main

// Self-test for the ZChip Code skeleton: config loading, the
// provider registry (including the product owner's Claude
// exclusion), zmath resolution, and the passthrough plumbing
// against a stand-in executable the test writes itself — a shell
// script on POSIX, a .cmd batch file on Windows — so the test
// never needs, or touches, a real zmath installation. The
// passthrough checks verify stdout passthrough and exit-code
// propagation on every platform. Exit code is non-zero on any
// failure.

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type selfTest struct{ failures int }

func (t *selfTest) check(name string, ok bool, detail string) {
	status := "PASS"
	if !ok {
		status = "FAIL"
		t.failures++
	}
	fmt.Printf("[%s] %s — %s\n", status, name, detail)
}

func runSelfTest(cfg Config) int {
	t := &selfTest{}
	fmt.Println("zchip-code self-test (skeleton; no engine claims)")

	// Config defaults.
	d := DefaultConfig()
	t.check("default config", d.ZMathPath == "zmath" && d.Providers["openai"].APIKeyEnv == "OPENAI_API_KEY",
		"zmath on PATH, keys by environment variable only")

	// Registry and the exclusion.
	reg := NewRegistry(cfg)
	_, err := reg.Get("openai")
	t.check("openai plug-in registered", err == nil, fmt.Sprint(err))
	_, err = reg.Get("meta")
	t.check("meta plug-in registered (stub)", err == nil, fmt.Sprint(err))
	_, err = reg.Get("claude")
	t.check("claude excluded by product decision", err == ErrClaudeExcluded, fmt.Sprint(err))
	_, err = reg.Get("nosuch")
	t.check("unknown provider rejected", err != nil && err != ErrClaudeExcluded, fmt.Sprint(err))

	// OpenAI plug-in refuses cleanly without a key.
	op, _ := reg.Get("openai")
	os.Unsetenv("OPENAI_API_KEY")
	_, err = op.Complete(context.Background(), "sys", "user")
	t.check("openai without key fails cleanly",
		err != nil && strings.Contains(err.Error(), "OPENAI_API_KEY"), fmt.Sprint(err))

	// Meta stub says what it is.
	mp, _ := reg.Get("meta")
	_, err = mp.Complete(context.Background(), "sys", "user")
	t.check("meta stub is honest", err != nil && strings.Contains(err.Error(), "stub"), fmt.Sprint(err))

	// zmath resolution failure is a clean error, not a panic.
	missing := DefaultConfig()
	missing.ZMathPath = filepath.Join(os.TempDir(), "zchip-definitely-no-zmath-here")
	_, err = ResolveZMath(missing)
	t.check("missing zmath path reported", err != nil, fmt.Sprint(err))

	// Passthrough plumbing against a stand-in executable the
	// test writes itself. The stand-in echoes its arguments and
	// exits 7 when one of them is "fail", so the checks verify
	// both stdout passthrough and exit-code propagation.
	tmp, err := os.MkdirTemp("", "zchip-code-selftest-*")
	if err != nil {
		fmt.Println("self-test: temp dir:", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	standin, script := standIn(tmp)
	if err := os.WriteFile(standin, []byte(script), 0o755); err != nil {
		fatal(err)
	}
	fcfg := DefaultConfig()
	fcfg.ZMathPath = standin
	bin, err := ResolveZMath(fcfg)
	t.check("stand-in zmath resolves", err == nil && bin == standin, bin)
	out, code, err := runCaptured(fcfg, "version")
	t.check("passthrough executes and stdout passes through",
		err == nil && code == 0 && strings.Contains(out, "fakemath:version"),
		fmt.Sprintf("code=%d out=%q err=%v", code, strings.TrimSpace(out), err))
	out, code, err = runCaptured(fcfg, "fail")
	t.check("passthrough propagates exit code",
		err == nil && code == 7 && strings.Contains(out, "fakemath:fail"),
		fmt.Sprintf("code=%d out=%q err=%v", code, strings.TrimSpace(out), err))

	t.check("64 V14 phase readouts reconstruct with fixed budgets", phaseCheck(), "")
	if t.failures == 0 {
		fmt.Println("self-test: all checks passed")
		return 0
	}
	fmt.Printf("self-test: %d check(s) FAILED\n", t.failures)
	return 1
}

// standIn returns the path and contents of a fake zmath
// executable for the passthrough checks, native to the platform:
// a shell script on POSIX, a batch file on Windows. Go's os/exec
// invokes .cmd files through cmd.exe — the same invocation path
// a real zmath.cmd would take — so the Windows checks exercise
// the passthrough exactly as production would. Both forms echo
// "fakemath:<args>" on stdout and exit 7 when an argument is
// "fail", 0 otherwise.
func standIn(dir string) (string, string) {
	if runtime.GOOS == "windows" {
		return filepath.Join(dir, "fakemath.cmd"),
			"@echo off\r\n" +
				"echo fakemath:%*\r\n" +
				"for %%a in (%*) do if \"%%a\"==\"fail\" exit /b 7\r\n" +
				"exit /b 0\r\n"
	}
	return filepath.Join(dir, "fakemath"),
		"#!/bin/sh\n" +
			"echo \"fakemath:$*\"\n" +
			"for a in \"$@\"; do\n" +
			"  if [ \"$a\" = \"fail\" ]; then exit 7; fi\n" +
			"done\n" +
			"exit 0\n"
}

// runCaptured runs the passthrough with this process's stdout
// redirected to a pipe, so a check can verify that the child's
// output really reaches the caller's stdout (RunZMath attaches
// the child's stdio to ours). Returns what the child wrote.
func runCaptured(cfg Config, args ...string) (string, int, error) {
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		return "", 0, err
	}
	os.Stdout = w
	code, runErr := RunZMath(cfg, args...)
	w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	r.Close()
	return buf.String(), code, runErr
}
