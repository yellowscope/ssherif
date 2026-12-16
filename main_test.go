package main

import "testing"

func TestReservedSubcommandDispatch(t *testing.T) {
	for _, args := range [][]string{
		{"servers", "--help"},
		{"groups", "--help"},
		{"sessions", "--help"},
		{"update", "--help"},
		{"help"},
	} {
		if code := run(args, nil); code != 0 {
			t.Fatalf("run(%v) = %d", args, code)
		}
	}
	if code := run([]string{"servers", "bogus"}, nil); code != 2 {
		t.Fatalf("unknown subcommand exit = %d", code)
	}
}
