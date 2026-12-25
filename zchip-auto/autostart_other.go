//go:build !linux && !windows

package main

import "errors"

// Auto-start registration is implemented for Windows and Linux in
// this skeleton. Other platforms report honestly instead of
// pretending.

func autostartEnable() (string, error) {
	return "", errors.New("auto-start registration is not implemented for this platform in the skeleton build")
}

func autostartDisable() (string, error) {
	return "", errors.New("auto-start registration is not implemented for this platform in the skeleton build")
}

func autostartStatus() (bool, string) {
	return false, "auto-start not implemented for this platform in the skeleton build"
}
