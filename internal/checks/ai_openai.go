package checks

import (
	"context"
	"fmt"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
	"github.com/joshcheng820222/media-check/internal/netinfo"
)

const (
	openaiAPIURL   = "https://api.openai.com/v1/models"
	openaiTraceURL = "https://chatgpt.com/cdn-cgi/trace"
)

// OpenAICheck tests OpenAI / ChatGPT regional & VPN eligibility.
func OpenAICheck() Check {
	return Check{
		ID:    "openai",
		Name:  "OpenAI ChatGPT",
		Group: "ai",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runOpenAI(ctx, client, openaiAPIURL, openaiTraceURL)
		},
	}
}

func runOpenAI(ctx context.Context, client *httpclient.Client, apiURL, traceURL string) Result {
	resp, err := client.Get(ctx, apiURL, map[string]string{
		"Accept": "application/json",
	})
	if err != nil {
		return netErrorResult("openai", "OpenAI ChatGPT", "ai", err)
	}

	var payload struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error"`
	}

	cls, decErr := resp.DecodeJSON(&payload)
	if cls.Blocked {
		return newResult("openai", "OpenAI ChatGPT", "ai", StatusBlocked, "", cls.Detail)
	}
	if decErr != nil {
		if resp.StatusCode == 403 {
			return newResult("openai", "OpenAI ChatGPT", "ai", StatusBlocked, "", "HTTP 403")
		}
		return newResult("openai", "OpenAI ChatGPT", "ai", StatusUnexpected, "", decErr.Error())
	}

	code := strings.ToLower(strings.TrimSpace(payload.Error.Code))
	msg := strings.ToLower(strings.TrimSpace(payload.Error.Message))

	if code == "unsupported_country_region_territory" ||
		strings.Contains(msg, "not supported") && strings.Contains(msg, "country") {
		region := fetchTraceRegion(ctx, client, traceURL)
		return newResult("openai", "OpenAI ChatGPT", "ai", StatusUnsupported, region, "Region not supported")
	}

	if resp.StatusCode == 403 {
		if strings.Contains(msg, "vpn") || strings.Contains(msg, "proxy") || strings.Contains(code, "vpn") {
			return newResult("openai", "OpenAI ChatGPT", "ai", StatusBlocked, "", "VPN Blocked")
		}
		detail := strings.TrimSpace(payload.Error.Code)
		if detail == "" {
			detail = "HTTP 403"
		}
		return newResult("openai", "OpenAI ChatGPT", "ai", StatusBlocked, "", detail)
	}

	// 401 missing/invalid API key means the IP & region passed geo/VPN checks.
	if resp.StatusCode == 401 || strings.Contains(msg, "api key") || strings.Contains(code, "missing_bearer") {
		region := fetchTraceRegion(ctx, client, traceURL)
		return newResult("openai", "OpenAI ChatGPT", "ai", StatusUnlocked, region, "")
	}

	return newResult("openai", "OpenAI ChatGPT", "ai", StatusUnexpected, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
}

func fetchTraceRegion(ctx context.Context, client *httpclient.Client, traceURL string) string {
	if traceURL == "" {
		return ""
	}
	resp, err := client.Get(ctx, traceURL, nil)
	if err != nil || resp.StatusCode != 200 {
		return ""
	}
	kv := netinfo.ParseTrace(resp.BodyString())
	loc := strings.ToUpper(strings.TrimSpace(kv["loc"]))
	if loc == "XX" {
		return ""
	}
	return loc
}
