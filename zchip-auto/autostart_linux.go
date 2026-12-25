//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Auto-start on Linux, per ARCHITECTURE.md section 5.4: a per-user
// XDG autostart entry and a user-level systemd unit, both created
// only by an explicit install-time action, no privileges needed.

func autostartEnable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	desktop := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=ZChip\n" +
		"Comment=ZChip background service (certified kernels and V14 vault)\n" +
		"Exec=\"" + exe + "\" run\n" +
		"X-GNOME-Autostart-enabled=true\n" +
		"NoDisplay=true\n"
	deskPath := filepath.Join(home, ".config", "autostart", "zchip.desktop")
	if err := os.MkdirAll(filepath.Dir(deskPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(deskPath, []byte(desktop), 0o644); err != nil {
		return "", err
	}
	unit := "[Unit]\n" +
		"Description=ZChip background service\n" +
		"After=default.target\n\n" +
		"[Service]\n" +
		"ExecStart=\"" + exe + "\" run\n" +
		"Restart=on-failure\n\n" +
		"[Install]\n" +
		"WantedBy=default.target\n"
	unitPath := filepath.Join(home, ".config", "systemd", "user", "zchip.service")
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("wrote %s and %s", deskPath, unitPath)
	if out, err := exec.Command("systemctl", "--user", "enable", "zchip.service").CombinedOutput(); err == nil {
		msg += "; systemctl --user enable ok"
	} else {
		msg += fmt.Sprintf("; systemctl enable not completed (%v: %s)", err, out)
	}
	return msg, nil
}

func autostartDisable() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	exec.Command("systemctl", "--user", "disable", "--now", "zchip.service").Run()
	for _, p := range []string{
		filepath.Join(home, ".config", "autostart", "zchip.desktop"),
		filepath.Join(home, ".config", "systemd", "user", "zchip.service"),
	} {
		os.Remove(p)
	}
	return "removed XDG autostart entry and systemd user unit", nil
}

func autostartStatus() (bool, string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err.Error()
	}
	p := filepath.Join(home, ".config", "autostart", "zchip.desktop")
	if _, err := os.Stat(p); err == nil {
		return true, p
	}
	return false, "no autostart entry at " + p
}
