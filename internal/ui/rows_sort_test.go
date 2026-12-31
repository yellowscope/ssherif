package ui

import (
	"testing"

	"ssherif/internal/config"
)

func TestHierarchicalRowsSorted(t *testing.T) {
	cfg := config.New()
	cfg.Groups = []config.Group{
		{ID: "z", Name: "Zeta"},
		{ID: "a", Name: "Alpha"},
	}
	cfg.Servers = []config.Server{
		{ID: "sz", DisplayName: "Zulu", Host: "z.example.com"},
		{ID: "sa", DisplayName: "alpha", Host: "a.example.com"},
	}
	m := Model{cfg: cfg}
	rows := m.hierarchicalRows()

	want := []struct {
		kind RowKind
		id   string
	}{
		{RowGroup, "a"},
		{RowGroup, "z"},
		{RowServer, "sa"},
		{RowServer, "sz"},
		{RowLocal, ""},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %#v", rows)
	}
	for i := range want {
		if rows[i].Kind != want[i].kind {
			t.Fatalf("rows[%d] = %#v", i, rows[i])
		}
		id := rows[i].GroupID
		if rows[i].Kind == RowServer {
			id = rows[i].ServerID
		}
		if rows[i].Kind == RowLocal {
			id = ""
		}
		if id != want[i].id {
			t.Fatalf("rows[%d] id = %q, want %q (%#v)", i, id, want[i].id, rows)
		}
	}

	if cfg.Groups[0].ID != "z" || cfg.Servers[0].ID != "sz" {
		t.Fatalf("config was reordered: groups=%#v servers=%#v", cfg.Groups, cfg.Servers)
	}
}

func TestFilteredRowsSortedByGroupAndName(t *testing.T) {
	cfg := config.New()
	cfg.Groups = []config.Group{
		{
			ID: "z", Name: "Zeta",
			Servers: []config.Server{{ID: "m", DisplayName: "Mike", Host: "m.example.com"}},
		},
		{
			ID: "a", Name: "Alpha",
			Servers: []config.Server{{ID: "b", DisplayName: "Bravo", Host: "b.example.com"}},
		},
	}
	m := Model{cfg: cfg}
	rows := m.filteredRows()

	if len(rows) != 3 || rows[0].ServerID != "b" || rows[1].ServerID != "m" || rows[2].Kind != RowLocal {
		t.Fatalf("filtered rows = %#v", rows)
	}
}
