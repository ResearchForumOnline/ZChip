package main

// The bridge to Brady's zmath executable. ZChip Code is a shell
// around ZMath Code 0.1.8: running, calling, checking, the JSON
// bridge and the MCP server are all the engine's own surfaces
// (ARCHITECTURE.md section 1.1), invoked as a child process with
// the user's stdio attached. ZChip Code adds the ZChip pack, the
// benchmark entry points and the AI integration layer around it;
// it does not reimplement the engine.

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// ResolveZMath finds the zmath executable: an explicit path in the
// config is used as-is; a bare name is resolved on PATH.
func ResolveZMath(cfg Config) (string, error) {
	p := cfg.ZMathPath
	if p == "" {
		p = "zmath"
	}
	if filepath := p; containsPathSep(filepath) {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("zmath executable not found at %s", p)
		}
		return p, nil
	}
	if p == "zmath" && runtime.GOOS == "windows" {
		if exe, err := os.Executable(); err == nil {
			local, err := bundledRuntime(filepath.Dir(exe))
			if err != nil || local != "" {
				return local, err
			}
		}
	}
	found, err := exec.LookPath(p)
	if err != nil {
		return "", fmt.Errorf("zmath executable %q not found on PATH; "+
			"install ZMath Code 0.1.8 or set zmath_path in the config file", p)
	}
	return found, nil
}

func containsPathSep(p string) bool {
	for _, r := range p {
		if r == '/' || r == '\\' {
			return true
		}
	}
	return false
}

// RunZMath executes zmath with the given arguments, stdio attached,
// and returns its exit code.
func RunZMath(cfg Config, args ...string) (int, error) {
	bin, err := ResolveZMath(cfg)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(bin, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), nil
		}
		return 0, err
	}
	return 0, nil
}

// Only the developer bundle carries this user-owned stable engine. Resolve
// relative to Code itself, independent of the current working directory.
func bundledRuntime(dir string) (string, error) {
	path := filepath.Join(dir, "runtime", "zmath.exe")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() != 9727488 {
		return "", fmt.Errorf("unexpected local ZMath runtime, restore the developer bundle or set zmath_path")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, 9727489)); err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != "e0d5b50b9ab6b06720e50de5cc1e84b4cd8a61e7ec307c2b24db64bfa011b8fc" {
		return "", fmt.Errorf("local ZMath 0.1.8 verification failed, restore the developer bundle or set zmath_path")
	}
	return path, nil
}
