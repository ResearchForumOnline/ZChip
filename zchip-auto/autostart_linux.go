//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"zchip-auto/internal/login"
)

func linuxStartup(action string) (bool, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, "", err
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return false, "", err
	}
	return login.Configure(dir, exe, action, func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, e := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		s := strings.TrimSpace(string(out))
		if e != nil {
			return s, fmt.Errorf("systemctl --user %s: %w: %s", args[0], e, s)
		}
		return s, nil
	})
}

func autostartEnable() (string, error)  { _, s, e := linuxStartup("enable"); return s, e }
func autostartDisable() (string, error) { _, s, e := linuxStartup("disable"); return s, e }
func autostartStatus() (bool, string) {
	ok, s, e := linuxStartup("status")
	if e != nil {
		return false, e.Error()
	}
	return ok, s
}
