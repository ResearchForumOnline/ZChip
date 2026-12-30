// Package login owns the two Linux launch formats used by ZChip Auto.
// The command runner is injected so tests never touch a real login manager.
package login

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type systemctl func(...string) (string, error)

type launcher struct {
	path, body string
}

func launchers(dir, exe string) (launcher, launcher) {
	desktop := "[Desktop Entry]\nType=Application\nName=ZChip\nComment=ZChip background service (certified kernels and V14 vault)\nExec=\"" + exe + "\" run\nX-GNOME-Autostart-enabled=true\nNoDisplay=true\n"
	unit := "[Unit]\nDescription=ZChip background service\nAfter=default.target\n\n[Service]\nExecStart=\"" + exe + "\" run\nRestart=on-failure\n\n[Install]\nWantedBy=default.target\n"
	return launcher{filepath.Join(dir, "autostart", "zchip.desktop"), desktop}, launcher{filepath.Join(dir, "systemd", "user", "zchip.service"), unit}
}

func (l launcher) owned() (bool, error) {
	s, err := os.Lstat(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if s.Mode().IsRegular() && s.Size() == int64(len(l.body)) {
		data, err := os.ReadFile(l.path)
		if err != nil {
			return false, err
		}
		if string(data) == l.body {
			return true, nil
		}
	}
	return false, fmt.Errorf("different or modified launcher at %s, left untouched", l.path)
}

func (l launcher) install() error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0755); err != nil {
		return err
	}
	file, err := os.OpenFile(l.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = file.WriteString(l.body)
	err = errors.Join(err, file.Close())
	if err != nil {
		return errors.Join(err, os.Remove(l.path))
	}
	return nil
}

func (l launcher) remove() error {
	owned, err := l.owned()
	if err != nil || !owned {
		return err
	}
	return os.Remove(l.path)
}

const name = "zchip.service"

func enabled(run systemctl) (bool, error) {
	state, err := run("is-enabled", name)
	switch state {
	case "enabled":
		return err == nil, err
	case "disabled", "not-found":
		return false, nil
	}
	return false, fmt.Errorf("could not verify %s: %s", name, state)
}

// Configure prefers an existing launcher. New headless systems use
// systemd when available and graphical sessions can use XDG otherwise.
// Previous versions installed both. Migrate only after verifying systemd.
func Configure(dir, exe, action string, run systemctl) (bool, string, error) {
	if !filepath.IsAbs(dir) || !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\\\"\n\r\t$%"+string(rune(96))) {
		return false, "", errors.New("unsupported sign-in path")
	}
	desktop, unit := launchers(dir, exe)
	d, err := desktop.owned()
	if err != nil {
		return false, "", err
	}
	u, err := unit.owned()
	if err != nil {
		return false, "", err
	}
	switch action {
	case "status":
		if u {
			on, e := enabled(run)
			if e != nil {
				return d, "", e
			}
			return d || on, fmt.Sprintf("systemd enabled=%t, XDG entry=%t", on, d), nil
		}
		if d {
			return true, desktop.path, nil
		}
		return false, "No managed launcher", nil
	case "disable":
		if u {
			if _, err = run("disable", "--now", name); err != nil {
				return false, "", err
			}
			if on, err := enabled(run); err != nil || on {
				return false, "", errors.Join(errors.New("could not confirm systemd removal"), err)
			}
			if err = unit.remove(); err != nil {
				return false, "", err
			}
		}
		if d {
			if err = desktop.remove(); err != nil {
				return false, "", err
			}
		}
		return false, "No managed sign-in entry remains", nil
	case "enable":
		if !u {
			if d {
				return true, desktop.path, nil
			}
			state, e := run("show", "--property=LoadState", "--value", name)
			if e != nil {
				if err = desktop.install(); err != nil {
					return false, "", err
				}
				return true, desktop.path, nil
			}
			if state != "not-found" {
				return false, "", errors.New("another zchip.service already exists, left untouched")
			}
			if err = unit.install(); err != nil {
				return false, "", err
			}
		}
		if _, err = run("enable", name); err != nil {
			return false, "", err
		}
		if on, err := enabled(run); err != nil || !on {
			return false, "", errors.Join(errors.New("could not confirm systemd registration"), err)
		}
		if d {
			if err = desktop.remove(); err != nil {
				return false, "", err
			}
		}
		return true, unit.path, nil
	default:
		return false, "", errors.New("unknown startup action")
	}
}
