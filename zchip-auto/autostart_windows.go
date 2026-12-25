//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Auto-start on Windows, per ARCHITECTURE.md section 5.4: a per-user
// Run key under HKCU — no administrator privileges, no separate user
// action once the installer has run this.

const runKeyPath = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func autostartEnable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	out, err := exec.Command("reg", "add", runKeyPath, "/v", "ZChip",
		"/t", "REG_SZ", "/d", "\""+exe+"\" run", "/f").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("reg add: %v: %s", err, out)
	}
	return "registered HKCU Run key ZChip -> " + exe + " run", nil
}

func autostartDisable() (string, error) {
	out, err := exec.Command("reg", "delete", runKeyPath, "/v", "ZChip", "/f").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("reg delete: %v: %s", err, out)
	}
	return "removed HKCU Run key ZChip", nil
}

func autostartStatus() (bool, string) {
	out, err := exec.Command("reg", "query", runKeyPath, "/v", "ZChip").CombinedOutput()
	if err != nil {
		return false, "no ZChip value under " + runKeyPath
	}
	return true, strings.TrimSpace(string(out))
}
