package main

import (
	"testing"
	"time"

	"ssherif/internal/session"
)

func TestResolveSessionTarget(t *testing.T) {
	infos := []session.Info{
		{Name: "ssherif-web-2", ServerID: "web"},
		{Name: "ssherif-web", ServerID: "web"},
		{Name: "ssherif-db", ServerID: "db"},
	}
	if info, err := resolveSessionTarget(infos, "1"); err != nil || info.Name != "ssherif-web-2" {
		t.Fatalf("index = %#v err = %v", info, err)
	}
	if info, err := resolveSessionTarget(infos, "ssherif-db"); err != nil || info.Name != "ssherif-db" {
		t.Fatalf("name = %#v err = %v", info, err)
	}
	if info, err := resolveSessionTarget(infos, "web"); err != nil || info.Name != "ssherif-web-2" {
		t.Fatalf("server id = %#v err = %v", info, err)
	}
	for _, arg := range []string{"0", "9", "missing"} {
		if _, err := resolveSessionTarget(infos, arg); err == nil {
			t.Fatalf("expected %q to fail", arg)
		}
	}
}

func TestFormatSessionAge(t *testing.T) {
	if got := formatSessionAge(time.Time{}); got != "-" {
		t.Fatalf("zero age = %q", got)
	}
	if got := formatSessionAge(time.Now().Add(-30 * time.Second)); got != "just now" {
		t.Fatalf("recent age = %q", got)
	}
	if got := formatSessionAge(time.Now().Add(-2 * time.Hour)); got != "2h ago" {
		t.Fatalf("hour age = %q", got)
	}
}
