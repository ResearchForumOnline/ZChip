//go:build !windows || !amd64

package main

import (
	"fmt"
	"os"
)

const hasArchive = false

func launchArchive()                       {}
func cmdArchiveDesktop(paths []string) int { return cmdArchive(paths) }
func cmdArchive([]string) int {
	fmt.Fprintln(os.Stderr, "Verified ZIP creation requires ZChip Auto for Windows x64.")
	return 2
}
