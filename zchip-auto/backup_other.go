//go:build !windows

package main

import "os"

func linkOriginal(path, staged string, info os.FileInfo) (string, *os.File) { return "", nil }
