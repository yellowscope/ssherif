package probe

import (
	"net"
	"testing"
	"time"
)

func TestProbeUpAndDown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	port := addr.Port
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err == nil {
			_ = conn.Close()
		}
	}()

	p := New(500*time.Millisecond, 1)
	result := p.Probe("127.0.0.1", port)
	if result.State != Up {
		t.Fatalf("state = %v, err = %v", result.State, result.Err)
	}
	_ = ln.Close()
	<-done

	result = p.Probe("127.0.0.1", port)
	if result.State != Down {
		t.Fatalf("closed port state = %v", result.State)
	}
}

func TestProbeInvalidHost(t *testing.T) {
	p := New(100*time.Millisecond, 1)
	result := p.Probe(" ", 22)
	if result.State != Down || result.Err == nil {
		t.Fatalf("result = %#v", result)
	}
}

func TestProbeString(t *testing.T) {
	for _, tc := range []struct {
		state State
		want  string
	}{
		{Unknown, "unknown"},
		{Pending, "pending"},
		{Up, "up"},
		{Down, "down"},
	} {
		if got := tc.state.String(); got != tc.want {
			t.Fatalf("State(%d) = %q, want %q", tc.state, got, tc.want)
		}
	}
}

func TestProbePortValidation(t *testing.T) {
	p := New(100*time.Millisecond, 1)
	if result := p.Probe("localhost", 0); result.State != Down {
		t.Fatalf("port 0 result = %v", result.State)
	}
	if result := p.Probe("localhost", 70000); result.State != Down {
		t.Fatalf("port 70000 result = %v", result.State)
	}
}
