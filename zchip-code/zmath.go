package main

// The bridge to Brady's zmath executable. ZChip Code is a shell
// around ZMath Code 0.1.8: running, calling, checking, the JSON
// bridge and the MCP server are all the engine's own surfaces
// (ARCHITECTURE.md section 1.1), invoked as a child process with
// the user's stdio attached. ZChip Code adds the ZChip pack, the
// benchmark entry points and the AI integration layer around it;
// it does not reimplement the engine.

import (
	"fmt"
	"os"
	"os/exec"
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
