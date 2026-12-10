package config

import "testing"

func TestAllServersSorted(t *testing.T) {
	cfg := New()
	cfg.Servers = []Server{
		{ID: "z", DisplayName: "Zulu", Host: "z.example.com"},
		{ID: "a", DisplayName: "alpha", Host: "a.example.com"},
	}
	cfg.Groups = []Group{
		{
			ID: "zeta", Name: "zeta",
			Servers: []Server{{ID: "m", DisplayName: "Mike", Host: "m.example.com"}},
		},
		{
			ID: "alpha", Name: "Alpha",
			Servers: []Server{{ID: "b", DisplayName: "Bravo", Host: "b.example.com"}},
		},
	}

	refs := cfg.AllServersSorted()
	want := []string{"a", "z", "b", "m"}
	if len(refs) != len(want) {
		t.Fatalf("len = %d, want %d", len(refs), len(want))
	}
	for i := range want {
		if refs[i].Server.ID != want[i] {
			t.Fatalf("refs[%d] = %q, want %q (%#v)", i, refs[i].Server.ID, want[i], refs)
		}
	}

	if cfg.Servers[0].ID != "z" || cfg.Groups[0].ID != "zeta" {
		t.Fatalf("config was reordered: servers=%#v groups=%#v", cfg.Servers, cfg.Groups)
	}
}

func TestAllServersSortedTieBreakers(t *testing.T) {
	cfg := New()
	cfg.Servers = []Server{
		{ID: "b", DisplayName: "Same", Host: "b.example.com"},
		{ID: "a", DisplayName: "same", Host: "a.example.com"},
		{ID: "c", DisplayName: "", Host: "Alpha"},
	}
	refs := cfg.AllServersSorted()
	want := []string{"c", "b", "a"}
	for i := range want {
		if refs[i].Server.ID != want[i] {
			t.Fatalf("refs[%d] = %q, want %q (%#v)", i, refs[i].Server.ID, want[i], refs)
		}
	}
}
