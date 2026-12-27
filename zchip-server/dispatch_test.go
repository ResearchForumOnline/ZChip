package main

import (
	"slices"
	"testing"
)

func TestServerCommandDispatch(t *testing.T) {
	for _, tc := range []struct {
		args []string
		cmd  string
		rest []string
	}{
		{nil, "serve", nil},
		{[]string{"serve"}, "serve", nil},
		{[]string{"run"}, "run", nil},
		{[]string{"-h"}, "-h", nil},
		{[]string{"--help"}, "--help", nil},
		{[]string{"--version"}, "--version", nil},
		{[]string{"serve", "--help"}, "help", nil},
		{[]string{"run", "-h"}, "help", nil},
		{[]string{"--data-dir", "state", "--help"}, "help", nil},
		{[]string{"model", "my model.gguf"}, "model", []string{"my model.gguf"}},
		{[]string{"route", "dot", "8", "-config", "x"}, "route", []string{"dot", "8", "-config", "x"}},
		{[]string{"--unknown"}, "--unknown", nil}, // main rejects unknown commands
	} {
		cmd, rest, err := serverCommand(tc.args)
		if err != nil || cmd != tc.cmd || !slices.Equal(rest, tc.rest) {
			t.Errorf("%q got command %q, args %q, error %v", tc.args, cmd, rest, err)
		}
	}
}

func TestServerCommandPreservesServiceFlags(t *testing.T) {
	for _, flags := range [][]string{
		{"-config", "config with spaces.json"},
		{"--data-dir", "data files"},
		{"--config", "./-local-config", "-data-dir", "data files"},
		{"-data-dir", "data files", "--config", "config.json"},
	} {
		for _, prefix := range [][]string{nil, {"serve"}, {"run"}} {
			args := append(slices.Clone(prefix), flags...)
			cmd, rest, err := serverCommand(args)
			want := "serve"
			if len(prefix) > 0 {
				want = prefix[0]
			}
			if err != nil || cmd != want || !slices.Equal(rest, flags) {
				t.Errorf("%q got command %q, args %q, error %v", args, cmd, rest, err)
			}
		}
	}
}

func TestServerCommandRejectsMalformedServiceArguments(t *testing.T) {
	for _, args := range [][]string{
		{"-config", "cfg.json", "model", "download.gguf"},
		{"-data-dir", "state", "--unknown"},
		{"--config"}, {"--data-dir", ""},
		{"serve", "--config", "--help"},
		{"serve", "model", "download.gguf"},
		{"serve", "-config", "--data-dir", "state"},
		{"serve", "--unknown", "value"},
		{"run", "unexpected"},
		{"run", "--data-dir", "state", "-config"},
	} {
		if cmd, _, err := serverCommand(args); err == nil || cmd == "serve" || cmd == "run" {
			t.Errorf("unsafe dispatch %q as %q, error %v", args, cmd, err)
		}
	}
}
