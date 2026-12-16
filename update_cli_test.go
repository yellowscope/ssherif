package main

import "testing"

func TestUpdateUsageErrors(t *testing.T) {
	if code := run([]string{"update", "--bogus"}, nil); code != 2 {
		t.Fatalf("unknown flag exit = %d", code)
	}
	if code := run([]string{"update", "extra"}, nil); code != 2 {
		t.Fatalf("extra argument exit = %d", code)
	}
}
