//go:build !windows

package main

import (
	"context"
	"errors"
)

// Automatic model discovery is Windows-only. Explicit CLI operations
// elsewhere continue to use the normal model tools.
func discoverModelPaths(ctx context.Context) ([]string, error) { return nil, ctx.Err() }
func discoverTalkProfile(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, ensureLocalPath("")
}
func talkModelBytes(path string) (int64, error) {
	return 0, ensureLocalPath(path)
}
func ensureLocalPath(path string) error {
	return errors.New("automatic model checks require Windows local storage")
}
func diskCheckAllowed(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ensureLocalPath(path)
}
