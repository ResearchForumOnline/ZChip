package login

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSingleBackendAndLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.ToSlash(filepath.Join(dir, "Apps", "ZChip Auto"))
	desk, unit := launchers(dir, exe)
	active := false
	manager := func(args ...string) (string, error) {
		switch args[0] {
		case "show":
			return "not-found", nil
		case "enable":
			active = true
		case "disable":
			active = false
		case "is-enabled":
			if active {
				return "enabled", nil
			}
			return "disabled", errors.New("disabled")
		default:
			t.Fatal(args)
		}
		return "", nil
	}
	expect := func(action string, on, d, u bool) {
		got, detail, err := Configure(dir, exe, action, manager)
		if err != nil || got != on {
			t.Fatalf("%s %v %s: %v", action, got, detail, err)
		}
		for _, v := range []struct {
			file launcher
			want bool
		}{{desk, d}, {unit, u}} {
			present, e := v.file.owned()
			if e != nil || present != v.want {
				t.Fatalf("%s after %s: %v, %v", v.file.path, action, present, e)
			}
		}
	}
	expect("status", false, false, false)
	expect("enable", true, false, true)
	expect("status", true, false, true)
	if err := desk.install(); err != nil {
		t.Fatal(err)
	}
	expect("enable", true, false, true)
	if _, _, err := Configure(dir, exe, "disable", func(...string) (string, error) { return "", errors.New("offline") }); err == nil {
		t.Fatal("ignored failed removal")
	}
	expect("status", true, false, true)
	expect("disable", false, false, false)
	expect("disable", false, false, false)
}

func TestFallbackAndUnrelatedLauncher(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.ToSlash(filepath.Join(dir, "ZChip Auto"))
	run := func(...string) (string, error) { return "", errors.New("no user manager") }
	desk, unit := launchers(dir, exe)
	if on, _, err := Configure(dir, exe, "enable", run); err != nil || !on {
		t.Fatal(err)
	}
	if _, err := os.Stat(unit.path); !os.IsNotExist(err) {
		t.Fatal("second launcher created")
	}
	if err := os.WriteFile(desk.path, []byte("not ours"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"status", "enable", "disable"} {
		if _, _, err := Configure(dir, exe, action, run); err == nil {
			t.Fatalf("accepted different launcher for %s", action)
		}
		if data, err := os.ReadFile(desk.path); err != nil || string(data) != "not ours" {
			t.Fatal("launcher modified")
		}
	}
}
