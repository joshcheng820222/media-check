package checks

import (
	"context"
	"strings"
	"time"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

// Status represents a standardized check outcome.
type Status string

const (
	StatusUnlocked    Status = "unlocked"
	StatusOriginals   Status = "originals"
	StatusUnavailable Status = "unavailable"
	StatusUnsupported Status = "unsupported"
	StatusBlocked     Status = "blocked"
	StatusUnexpected  Status = "unexpected"
	StatusError       Status = "error"
)

// Result holds the structured outcome of a single service check.
type Result struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Group     string `json:"group"`
	Status    Status `json:"status"`
	Region    string `json:"region,omitempty"`
	Detail    string `json:"detail,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
}

// Check defines a single unlock probe belonging to a group.
type Check struct {
	ID    string
	Name  string
	Group string
	Run   func(ctx context.Context, client *httpclient.Client) Result
}

// GroupInfo describes a selectable check group.
type GroupInfo struct {
	ID          string
	Title       string
	Description string
	Checks      []Check
}

func newResult(id, name, group string, status Status, region, detail string) Result {
	return Result{
		ID:     id,
		Name:   name,
		Group:  group,
		Status: status,
		Region: strings.ToUpper(strings.TrimSpace(region)),
		Detail: strings.TrimSpace(detail),
	}
}

func netErrorResult(id, name, group string, err error) Result {
	msg := "request failed"
	if err != nil {
		s := err.Error()
		switch {
		case strings.Contains(s, "context deadline exceeded"), strings.Contains(s, "Client.Timeout"):
			msg = "timeout"
		case strings.Contains(s, "network is unreachable"), strings.Contains(s, "no route to host"):
			msg = "network unreachable"
		case strings.Contains(s, "connection reset"):
			msg = "connection reset"
		case strings.Contains(s, "connection refused"):
			msg = "connection refused"
		case strings.Contains(s, "no such host"):
			msg = "DNS failed"
		case strings.Contains(s, "tls:") || strings.Contains(s, "x509:"):
			msg = "TLS error"
		default:
			if len(s) > 80 {
				s = s[:80] + "..."
			}
			msg = s
		}
	}
	return newResult(id, name, group, StatusError, "", msg)
}

func withLatency(res Result, start time.Time) Result {
	res.LatencyMS = time.Since(start).Milliseconds()
	return res
}
