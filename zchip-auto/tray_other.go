//go:build !windows

package main

import (
	"context"
	"log"
	"os/exec"
	"runtime"
)

// startTray on non-Windows platforms: this skeleton has no native
// tray icon there. The service runs headless; the same controls
// live on the local status page and the CLI (zchip-auto off / on /
// status). That is a stated limitation of the skeleton, recorded in
// PACKAGING.md — the Windows tray is the launch target's UI.
func startTray(context.Context, TrayEvents) {
	log.Printf("zchip: tray icon not available in this build on this platform; " +
		"status page and CLI provide the same controls")
}

// openStatusPage opens the local status page in the default browser.
func openStatusPage(url string) {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	exec.Command(opener, url).Start()
}
