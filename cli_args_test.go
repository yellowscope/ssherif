package main

import (
	"reflect"
	"testing"
)

func TestParseOptionsAnyOrder(t *testing.T) {
	values, flags, provided, positionals, err := parseOptions(
		[]string{"host", "-p", "2222", "--save", "--group=A/B", "--name", "Web"},
		map[string]string{"-p": "port", "--group": "group", "--name": "name"},
		map[string]string{"--save": "save"},
	)
	if err != nil {
		t.Fatalf("parseOptions: %v", err)
	}
	if !reflect.DeepEqual(positionals, []string{"host"}) {
		t.Fatalf("positionals = %#v", positionals)
	}
	if values["port"] != "2222" || values["group"] != "A/B" || values["name"] != "Web" {
		t.Fatalf("values = %#v", values)
	}
	if !flags["save"] || !provided["save"] {
		t.Fatalf("save flag = %#v provided = %#v", flags, provided)
	}
}

func TestParseOptionsDoubleDash(t *testing.T) {
	_, _, _, positionals, err := parseOptions([]string{"--", "--not-a-flag"}, nil, nil)
	if err != nil {
		t.Fatalf("parseOptions: %v", err)
	}
	if !reflect.DeepEqual(positionals, []string{"--not-a-flag"}) {
		t.Fatalf("positionals = %#v", positionals)
	}
}

func TestParseOptionsUnknown(t *testing.T) {
	if _, _, _, _, err := parseOptions([]string{"--bogus"}, nil, nil); err == nil {
		t.Fatal("expected an error")
	}
}

func TestParsePort(t *testing.T) {
	if port, err := parsePort("2222"); err != nil || port != 2222 {
		t.Fatalf("port = %d, err = %v", port, err)
	}
	for _, raw := range []string{"", "0", "65536", "nope"} {
		if _, err := parsePort(raw); err == nil {
			t.Fatalf("expected %q to fail", raw)
		}
	}
}

func TestParseAndMergeTags(t *testing.T) {
	got := parseTags(" prod, web ,prod,,EU ")
	want := []string{"prod", "web", "EU"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tags = %#v", got)
	}
	merged := mergeTags([]string{"prod", "db"}, []string{"DB", "web", "prod"})
	want = []string{"prod", "db", "web"}
	if !reflect.DeepEqual(merged, want) {
		t.Fatalf("merged = %#v", merged)
	}
	if mergeTags(nil, []string{" ", ""}) != nil {
		t.Fatal("expected nil for empty tags")
	}
}

func TestParseTarget(t *testing.T) {
	cases := []struct {
		target   string
		userFlag string
		user     string
		host     string
		wantErr  bool
	}{
		{target: "deploy@example.com", user: "deploy", host: "example.com"},
		{target: "example.com", host: "example.com"},
		{target: "example.com", userFlag: "admin", user: "admin", host: "example.com"},
		{target: "deploy@example.com", userFlag: "admin", user: "admin", host: "example.com"},
		{target: "@example.com", host: "example.com"},
		{target: "", wantErr: true},
		{target: "user@", wantErr: true},
		{target: "bad host", wantErr: true},
	}
	for _, tc := range cases {
		user, host, err := parseTarget(tc.target, tc.userFlag)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("parseTarget(%q, %q) expected error", tc.target, tc.userFlag)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parseTarget(%q, %q): %v", tc.target, tc.userFlag, err)
		}
		if user != tc.user || host != tc.host {
			t.Fatalf("parseTarget(%q, %q) = %q, %q", tc.target, tc.userFlag, user, host)
		}
	}
}
