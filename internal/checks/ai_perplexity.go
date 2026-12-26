package checks

import (
	"context"
	"fmt"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const (
	perplexitySessionURL = "https://www.perplexity.ai/api/auth/session"
	perplexityAPIURL     = "https://api.perplexity.ai/chat/completions"
)

// PerplexityCheck tests Perplexity AI web session and API reachability.
func PerplexityCheck() Check {
	return Check{
		ID:    "perplexity",
		Name:  "Perplexity AI",
		Group: "ai",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runPerplexity(ctx, client, perplexitySessionURL, perplexityAPIURL)
		},
	}
}

func runPerplexity(ctx context.Context, client *httpclient.Client, sessionURL, apiURL string) Result {
	resp, err := client.Get(ctx, sessionURL, map[string]string{
		"Accept": "application/json",
	})
	if err != nil {
		return netErrorResult("perplexity", "Perplexity AI", "ai", err)
	}

	var session map[string]any
	cls, decErr := resp.DecodeJSON(&session)
	if !cls.Blocked && decErr == nil && resp.StatusCode == 200 {
		return newResult("perplexity", "Perplexity AI", "ai", StatusUnlocked, "", "")
	}

	// If web endpoint hit Cloudflare challenge, verify API endpoint as fallback.
	if apiURL != "" {
		apiResp, apiErr := client.Post(ctx, apiURL, "application/json", []byte(`{}`), map[string]string{
			"Accept": "application/json",
		})
		if apiErr == nil {
			var apiPayload struct {
				Error struct {
					Type string `json:"type"`
				} `json:"error"`
			}
			apiCls, apiDecErr := apiResp.DecodeJSON(&apiPayload)
			if !apiCls.Blocked && apiDecErr == nil && (apiResp.StatusCode == 401 || apiPayload.Error.Type == "invalid_api_key") {
				detail := ""
				if cls.Blocked {
					detail = "API OK (Web " + cls.Detail + ")"
				}
				return newResult("perplexity", "Perplexity AI", "ai", StatusUnlocked, "", detail)
			}
		}
	}

	if cls.Blocked {
		return newResult("perplexity", "Perplexity AI", "ai", StatusBlocked, "", cls.Detail)
	}
	if resp.StatusCode == 403 || resp.StatusCode == 451 {
		return newResult("perplexity", "Perplexity AI", "ai", StatusBlocked, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
	}
	if decErr != nil {
		return newResult("perplexity", "Perplexity AI", "ai", StatusUnexpected, "", decErr.Error())
	}
	return newResult("perplexity", "Perplexity AI", "ai", StatusUnexpected, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
}
