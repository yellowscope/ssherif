package main

import (
	"reflect"
	"testing"

	"ssherif/internal/config"
)

func TestParseGroupPath(t *testing.T) {
	got, err := parseGroupPath(" Production / Web/EU ")
	if err != nil {
		t.Fatalf("parseGroupPath: %v", err)
	}
	want := []string{"Production", "Web", "EU"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("path = %#v", got)
	}
	if path, err := parseGroupPath(""); err != nil || path != nil {
		t.Fatalf("empty path = %#v err = %v", path, err)
	}
	if _, err := parseGroupPath("A//B"); err == nil {
		t.Fatal("expected empty segment error")
	}
}

func TestResolveGroupPathCreatesAndReuses(t *testing.T) {
	cfg := config.New()
	loc, err := resolveGroupPath(cfg, "Production/Web", true)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !loc.Created {
		t.Fatal("expected created groups")
	}
	if !reflect.DeepEqual(loc.Breadcrumb, []string{"Production", "Web"}) {
		t.Fatalf("breadcrumb = %#v", loc.Breadcrumb)
	}
	first := append([]string(nil), loc.Path...)

	loc, err = resolveGroupPath(cfg, "production/web", true)
	if err != nil {
		t.Fatalf("resolve existing: %v", err)
	}
	if loc.Created {
		t.Fatal("expected existing groups")
	}
	if !reflect.DeepEqual(loc.Path, first) {
		t.Fatalf("path = %#v, want %#v", loc.Path, first)
	}
	if len(cfg.Groups) != 1 || len(cfg.Groups[0].Subgroups) != 1 {
		t.Fatalf("groups = %#v", cfg.Groups)
	}
}

func TestResolveGroupPathAmbiguous(t *testing.T) {
	cfg := config.New()
	cfg.Groups = []config.Group{
		{ID: "a", Name: "Prod"},
		{ID: "b", Name: "prod"},
	}
	if _, err := resolveGroupPath(cfg, "Prod", true); err == nil {
		t.Fatal("expected ambiguity error")
	}
}

func TestResolveGroupPathNotFound(t *testing.T) {
	cfg := config.New()
	if _, err := resolveGroupPath(cfg, "Missing/Web", false); err == nil {
		t.Fatal("expected not-found error")
	}
}

func TestGroupPathLabel(t *testing.T) {
	if got := groupPathLabel(nil); got != "the top level" {
		t.Fatalf("label = %q", got)
	}
	if got := groupPathLabel([]string{"A", "B"}); got != "A / B" {
		t.Fatalf("label = %q", got)
	}
}
