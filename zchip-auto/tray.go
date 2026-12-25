package main

// Tray abstraction (ARCHITECTURE.md sections 2.1 and 5.4): one tray
// icon, a menu with the status page, the off switch and quit, and
// close-to-tray behaviour. Platform implementations:
//   - Windows: tray_windows.go (Win32 NotifyIcon, stdlib syscalls)
//   - everything else: tray_other.go (headless; the status page and
//     CLI carry the same controls — stated plainly, not hidden)

// TrayEvents are the user actions the tray can raise.
type TrayEvents struct {
	// OpenStatus asks the app to open the local status page.
	OpenStatus func()
	// ToggleOff flips the global off switch.
	ToggleOff func()
	// Quit asks the service to shut down entirely. Distinct from
	// closing the window, which only hides to the tray.
	Quit func()
	// IsOff reports the current off-switch state for menu labels.
	IsOff func() bool
}
