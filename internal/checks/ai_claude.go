package checks

import (
	"context"
	"fmt"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const (
	claudeLoginURL = "https://claude.ai/login"
	claudeAPIURL   = "https://api.anthropic.com/v1/messages"
	claudeTraceURL = "https://claude.ai/cdn-cgi/trace"
)

// ClaudeCheck tests Anthropic Claude availability via web login redirect and API fallback.
func ClaudeCheck() Check {
	return Check{
		ID:    "claude",
		Name:  "Anthropic Claude",
		Group: "ai",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runClaude(ctx, client, claudeLoginURL, claudeAPIURL, claudeTraceURL)
		},
	}
}

func runClaude(ctx context.Context, client *httpclient.Client, loginURL, apiURL, traceURL string) Result {
	resp, err := client.GetNoRedirect(ctx, loginURL, nil)
	if err != nil {
		return netErrorResult("claude", "Anthropic Claude", "ai", err)
	}

	locLower := strings.ToLower(resp.Location)
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if strings.Contains(locLower, "unavailable") || strings.Contains(locLower, "not-available") {
			region := fetchTraceRegion(ctx, client, traceURL)
			return newResult("claude", "Anthropic Claude", "ai", StatusUnsupported, region, "Region not supported")
		}
	}

	cls := resp.Classify()
	if !cls.Blocked && resp.StatusCode == 200 {
		region := fetchTraceRegion(ctx, client, traceURL)
		return newResult("claude", "Anthropic Claude", "ai", StatusUnlocked, region, "")
	}

	// Fallback to Anthropic API when web login triggers Cloudflare challenge or non-200.
	if apiURL != "" {
		apiResp, apiErr := client.Post(ctx, apiURL, "application/json", []byte(`{}`), map[string]string{
			"Accept":            "application/json",
			"anthropic-version": "2023-06-01",
		})
		if apiErr == nil {
			var payload struct {
				Error struct {
					Type    string `json:"type"`
					Message string `json:"message"`
				} `json:"error"`
			}
			apiCls, decErr := apiResp.DecodeJSON(&payload)
			if !apiCls.Blocked && decErr == nil {
				errType := strings.ToLower(strings.TrimSpace(payload.Error.Type))
				errMsg := strings.ToLower(strings.TrimSpace(payload.Error.Message))
				if apiResp.StatusCode == 401 || errType == "authentication_error" {
					region := fetchTraceRegion(ctx, client, traceURL)
					detail := ""
					if cls.Blocked {
						detail = "API OK (Web " + cls.Detail + ")"
					}
					return newResult("claude", "Anthropic Claude", "ai", StatusUnlocked, region, detail)
				}
				if apiResp.StatusCode == 403 && (errType == "forbidden" || strings.Contains(errMsg, "not allowed")) {
					region := fetchTraceRegion(ctx, client, traceURL)
					return newResult("claude", "Anthropic Claude", "ai", StatusUnsupported, region, "Region not supported")
				}
			}
		}
	}

	if cls.Blocked {
		return newResult("claude", "Anthropic Claude", "ai", StatusBlocked, "", cls.Detail)
	}
	if resp.StatusCode == 403 {
		return newResult("claude", "Anthropic Claude", "ai", StatusBlocked, "", "HTTP 403")
	}
	return newResult("claude", "Anthropic Claude", "ai", StatusUnexpected, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
}
