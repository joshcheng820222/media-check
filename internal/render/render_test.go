package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/joshcheng820222/media-check/internal/checks"
	"github.com/joshcheng820222/media-check/internal/httpclient"
	"github.com/joshcheng820222/media-check/internal/netinfo"
)

func sampleReport() Report {
	return Report{
		Version:   "v0.1.0",
		Timestamp: time.Date(2026, 12, 26, 8, 30, 0, 0, time.UTC),
		ElapsedMS: 950,
		Families: []FamilyReport{
			{
				Family: httpclient.FamilyIPv4,
				NetInfo: netinfo.Info{
					Family:    httpclient.FamilyIPv4,
					Available: true,
					IP:        "216.236.61.26",
					ASN:       "AS36002",
					ISP:       "GoMami Networks",
					Prefix:    "216.236.61.0/24",
					Country:   "HK",
				},
				Groups: []checks.GroupResult{
					{
						ID:    "global",
						Title: "Global Streaming",
						Results: []checks.Result{
							{ID: "netflix", Name: "Netflix", Group: "global", Status: checks.StatusUnlocked, Region: "HK", Detail: "Full", LatencyMS: 210},
							{ID: "dazn", Name: "DAZN", Group: "global", Status: checks.StatusBlocked, Detail: "CloudFront 403", LatencyMS: 120},
						},
					},
				},
			},
			{
				Family:  httpclient.FamilyIPv6,
				Skipped: true,
				Note:    "Not available (skipped)",
			},
		},
	}
}

func TestTerminalRenderNoColor(t *testing.T) {
	var buf bytes.Buffer
	if err := Terminal(&buf, sampleReport(), false); err != nil {
		t.Fatalf("Terminal failed: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "\033[") {
		t.Fatalf("expected no ANSI codes when useColor=false")
	}
	for _, want := range []string{"216.236.61.26 (HK)", "AS36002 · GoMami Networks", "Netflix", "Unlocked (HK)", "DAZN", "CloudFront 403", "Not available (skipped)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected output to contain %q, got:\n%s", want, out)
		}
	}
}

func TestJSONRenderSchema(t *testing.T) {
	var buf bytes.Buffer
	if err := JSON(&buf, sampleReport()); err != nil {
		t.Fatalf("JSON failed: %v", err)
	}
	var decoded Report
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}
	if decoded.Version != "v0.1.0" || len(decoded.Families) != 2 {
		t.Fatalf("unexpected decoded report: %+v", decoded)
	}
	if decoded.Families[0].Groups[0].Results[1].Status != checks.StatusBlocked {
		t.Fatalf("expected DAZN blocked in JSON schema")
	}
}
