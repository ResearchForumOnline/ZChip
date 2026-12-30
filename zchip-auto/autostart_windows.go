//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const runKeyPath = "Software\\Microsoft\\Windows\\CurrentVersion\\Run"

var errOtherStartup = errors.New("the ZChip sign-in entry is managed by another installation or has been changed; left untouched")

// A malformed value, a different type, extra arguments or a different
// executable is never treated as a launcher owned by this copy.
func ownsRunEntry(kind uint32, raw []uint16, expected string) bool {
	if kind != syscall.REG_SZ || len(raw) == 0 || raw[len(raw)-1] != 0 {
		return false
	}
	for _, unit := range raw[:len(raw)-1] {
		if unit == 0 {
			return false
		}
	}
	return strings.EqualFold(syscall.UTF16ToString(raw), expected)
}

func startupSetting(action string) (bool, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, "", err
	}
	command := "\"" + exe + "\" run"
	access := uint32(syscall.KEY_QUERY_VALUE)
	if action != "status" {
		access |= syscall.KEY_SET_VALUE
	}
	path, _ := syscall.UTF16PtrFromString(runKeyPath)
	name, _ := syscall.UTF16PtrFromString("ZChip")
	var key syscall.Handle
	err = syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, access, &key)
	if err == syscall.ERROR_FILE_NOT_FOUND && action != "enable" {
		return false, "No sign-in entry", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("opening Windows startup settings: %w", err)
	}
	defer syscall.RegCloseKey(key)

	var kind uint32
	raw := make([]uint16, 32768)
	size := uint32(len(raw) * 2)
	err = syscall.RegQueryValueEx(key, name, nil, &kind, (*byte)(unsafe.Pointer(&raw[0])), &size)
	present := err == nil
	if err != nil && err != syscall.ERROR_FILE_NOT_FOUND {
		return false, "", fmt.Errorf("reading Windows startup entry: %w", err)
	}
	if present && (size%2 != 0 || !ownsRunEntry(kind, raw[:size/2], command)) {
		return false, "", errOtherStartup
	}
	if action == "status" || (action == "enable") == present {
		if present {
			return true, command, nil
		}
		return false, "No sign-in entry", nil
	}
	api := syscall.NewLazyDLL("advapi32.dll")
	var status uintptr
	switch action {
	case "enable":
		data, err := syscall.UTF16FromString(command)
		if err != nil {
			return false, "", err
		}
		status, _, _ = api.NewProc("RegSetValueExW").Call(uintptr(key), uintptr(unsafe.Pointer(name)), 0, syscall.REG_SZ, uintptr(unsafe.Pointer(&data[0])), uintptr(2*len(data)))
	case "disable":
		status, _, _ = api.NewProc("RegDeleteValueW").Call(uintptr(key), uintptr(unsafe.Pointer(name)))
	default:
		return false, "", errors.New("unknown startup action")
	}
	if status != 0 {
		return false, "", syscall.Errno(status)
	}
	enabled, detail, err := startupSetting("status")
	if err == nil && enabled != (action == "enable") {
		err = errors.New("could not confirm Windows startup change")
	}
	return enabled, detail, err
}
func autostartEnable() (string, error)  { _, s, e := startupSetting("enable"); return s, e }
func autostartDisable() (string, error) { _, s, e := startupSetting("disable"); return s, e }
func autostartStatus() (bool, string) {
	ok, s, e := startupSetting("status")
	if e != nil {
		return false, e.Error()
	}
	return ok, s
}
