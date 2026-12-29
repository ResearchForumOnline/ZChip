//go:build windows && amd64

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"zchip-auto/internal/archive"
	"zchip-auto/internal/zipui"
)

const hasArchive = true

func cmdArchiveDesktop(paths []string) int {
	detachOwnConsole()
	if err := zipui.Open(paths); err != nil {
		fmt.Fprintln(os.Stderr, "archive:", err)
		return 1
	}
	return 0
}
func cmdArchive(args []string) int {
	if len(args) == 0 {
		return cmdArchiveDesktop(nil)
	}
	if args[0] == "-self-check" {
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "usage: zchip-auto archive -self-check EMPTY_LOCAL_DIRECTORY")
			return 2
		}
		if err := zipui.SelfCheck(args[1]); err != nil {
			fmt.Fprintln(os.Stderr, "archive:", err)
			return 1
		}
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return archive.Run(ctx, args)
}

// Keep the tray responsive. The independent archive window remains usable
// if the user quits the monitor while a ZIP is being checked.
func launchArchive() {
	self, err := os.Executable()
	if err == nil {
		cmd := exec.Command(self, "archive")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
		err = cmd.Start()
		if err == nil {
			_ = cmd.Process.Release()
			return
		}
	}
	fmt.Fprintln(os.Stderr, "archive:", err)
}
