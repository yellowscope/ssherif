package probe

import (
	"net"
	"strconv"
	"strings"
	"time"
)

type State int

const (
	Unknown State = iota
	Pending
	Up
	Down
)

func (s State) String() string {
	switch s {
	case Pending:
		return "pending"
	case Up:
		return "up"
	case Down:
		return "down"
	default:
		return "unknown"
	}
}

type Result struct {
	State     State
	Latency   time.Duration
	CheckedAt time.Time
	Err       error
}

type Prober struct {
	Timeout     time.Duration
	Concurrency int
	sem         chan struct{}
}

func New(timeout time.Duration, concurrency int) *Prober {
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	if concurrency <= 0 {
		concurrency = 8
	}
	return &Prober{
		Timeout:     timeout,
		Concurrency: concurrency,
		sem:         make(chan struct{}, concurrency),
	}
}

func (p *Prober) Probe(host string, port int) Result {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" {
		return Result{State: Down, CheckedAt: time.Now(), Err: errEmptyHost}
	}
	if port <= 0 || port > 65535 {
		return Result{State: Down, CheckedAt: time.Now(), Err: errInvalidPort}
	}

	p.sem <- struct{}{}
	defer func() { <-p.sem }()

	start := time.Now()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), p.Timeout)
	if err != nil {
		return Result{
			State:     Down,
			Latency:   time.Since(start),
			CheckedAt: time.Now(),
			Err:       err,
		}
	}
	_ = conn.Close()
	return Result{
		State:     Up,
		Latency:   time.Since(start),
		CheckedAt: time.Now(),
	}
}

type probeError string

func (e probeError) Error() string { return string(e) }

const (
	errEmptyHost   probeError = "host is empty"
	errInvalidPort probeError = "port must be between 1 and 65535"
)
