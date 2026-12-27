package main

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// CREATE_NO_WINDOW can still make GetConsoleProcessList report one
// process. The parent pipes the output and must not need a click.
func TestUnattendedModelDrop(t *testing.T) {
	if os.Getenv("ZCHIP_DROP_TEST_HELPER") == "1" {
		if interactiveDrop() {
			t.Fatal("hidden child requested a dialog")
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestUnattendedModelDrop$")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
	cmd.Env = append(os.Environ(), "ZCHIP_DROP_TEST_HELPER=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("probe failed: %v %s", err, out)
	}
}
