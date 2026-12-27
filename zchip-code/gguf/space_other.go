//go:build !windows && !linux && !darwin

package gguf

// Other platforms still check every write and publish only verified bytes.
func available(string) (uint64, error) { return ^uint64(0), nil }
