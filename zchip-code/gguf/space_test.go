package gguf

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSpaceForLargeCopy(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "new.gguf")
	for _, v := range []struct {
		free uint64
		fail bool
		ok   bool
	}{{0, false, false}, {30130932031, false, false}, {30130932032, false, true}, {60130932032, true, false}, {60130932032, false, true}} {
		e := spaceFor(out, 30130932032, func(p string) (uint64, error) {
			if p != filepath.Clean(dir) {
				t.Errorf("checking space on %q, want %q", p, filepath.Clean(dir))
			}
			if v.fail {
				return 0, errors.New("failed")
			}
			return v.free, nil
		})
		if (e == nil) != v.ok {
			t.Fatalf("%+v: %v", v, e)
		}
	}
}
