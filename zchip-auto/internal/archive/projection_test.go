//go:build windows && amd64

package archive

import "testing"

func TestSimFour(t *testing.T) {
	for i := 0; i < 20; i++ {
		for j := 0; j < 4; j++ {
			var u unitState
			_, e := u.project(i, j)
			if e != nil || u.mu.Gates != 4 {
				t.Fatal(i, j, e, u.mu)
			}
		}
	}
}
