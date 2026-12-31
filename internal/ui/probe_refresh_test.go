package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"ssherif/internal/probe"
)

func freshUp() probe.Result {
	return probe.Result{State: probe.Up, Latency: 10 * time.Millisecond, CheckedAt: time.Now()}
}

func TestEnteringGroupRefreshesStatus(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.probes["web"] = freshUp()
	m.selectGroup("prod")

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if !samePath(m.path, []string{"prod"}) {
		t.Fatalf("path = %v, want prod", m.path)
	}
	if cmd == nil {
		t.Fatal("entering a group should schedule a refresh")
	}
	if m.probes["web"].State != probe.Pending {
		t.Fatalf("web state = %v, want pending", m.probes["web"].State)
	}
	if !m.probing["web"] {
		t.Fatal("web should be marked probing")
	}
}

func TestGoingUpRefreshesStatus(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod", "db"}
	m.rebuildRows()
	m.probes["web"] = freshUp()

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = updated.(Model)
	if !samePath(m.path, []string{"prod"}) {
		t.Fatalf("path = %v, want prod", m.path)
	}
	if cmd == nil {
		t.Fatal("going up should schedule a refresh")
	}
	if m.probes["web"].State != probe.Pending {
		t.Fatalf("web state = %v, want pending", m.probes["web"].State)
	}
}

func TestReturningToBrowseRefreshesStatus(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.path = []string{"prod"}
	m.rebuildRows()
	m.mode = ModeHelp
	m.probes["web"] = freshUp()

	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.mode != ModeBrowse {
		t.Fatalf("mode = %v, want browse", m.mode)
	}
	if cmd == nil {
		t.Fatal("returning to browse should schedule a refresh")
	}
	if m.probes["web"].State != probe.Pending {
		t.Fatalf("web state = %v, want pending", m.probes["web"].State)
	}
}

func TestEnteringGroupSkipsInFlightProbe(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	m.probes["web"] = freshUp()
	m.probing["web"] = true

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.probes["web"].State != probe.Up {
		t.Fatalf("in-flight probe was restarted: state = %v", m.probes["web"].State)
	}
	if !m.probing["web"] {
		t.Fatal("in-flight probe should stay marked probing")
	}
}
