package checks

import (
	"context"
	"fmt"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const grokAPIURL = "https://api.x.ai/v1/models"

// GrokCheck tests xAI Grok API reachability and geo-restriction status.
func GrokCheck() Check {
	return Check{
		ID:    "grok",
		Name:  "xAI Grok",
		Group: "ai",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runGrok(ctx, client, grokAPIURL)
		},
	}
}

func runGrok(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, map[string]string{
		"Accept": "application/json",
	})
	if err != nil {
		return netErrorResult("grok", "xAI Grok", "ai", err)
	}

	var payload struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}

	cls, decErr := resp.DecodeJSON(&payload)
	if cls.Blocked {
		return newResult("grok", "xAI Grok", "ai", StatusBlocked, "", cls.Detail)
	}
	if decErr != nil {
		if resp.StatusCode == 403 || resp.StatusCode == 451 {
			return newResult("grok", "xAI Grok", "ai", StatusBlocked, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
		}
		return newResult("grok", "xAI Grok", "ai", StatusUnexpected, "", decErr.Error())
	}

	codeLower := strings.ToLower(strings.TrimSpace(payload.Code))
	errLower := strings.ToLower(strings.TrimSpace(payload.Error))

	if resp.StatusCode == 401 || strings.Contains(codeLower, "unauthenticated") || strings.Contains(errLower, "credentials") {
		return newResult("grok", "xAI Grok", "ai", StatusUnlocked, "", "")
	}

	if resp.StatusCode == 451 ||
		strings.Contains(errLower, "country") ||
		strings.Contains(errLower, "region") ||
		strings.Contains(errLower, "location") ||
		strings.Contains(codeLower, "unsupported") {
		return newResult("grok", "xAI Grok", "ai", StatusUnsupported, "", "Region not supported")
	}

	if resp.StatusCode == 403 {
		return newResult("grok", "xAI Grok", "ai", StatusBlocked, "", "HTTP 403")
	}

	return newResult("grok", "xAI Grok", "ai", StatusUnexpected, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
}
