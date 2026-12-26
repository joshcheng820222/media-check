package checks

import (
	"context"
	"fmt"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const copilotUserURL = "https://copilot.microsoft.com/c/api/user"

var copilotRestrictedRegions = map[string]bool{
	"CN": true,
	"RU": true,
	"BY": true,
	"KP": true,
	"IR": true,
	"SY": true,
	"CU": true,
}

// CopilotCheck tests Microsoft Copilot availability and detected region code.
func CopilotCheck() Check {
	return Check{
		ID:    "copilot",
		Name:  "Microsoft Copilot",
		Group: "ai",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runCopilot(ctx, client, copilotUserURL)
		},
	}
}

func runCopilot(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, map[string]string{
		"Accept": "application/json",
	})
	if err != nil {
		return netErrorResult("copilot", "Microsoft Copilot", "ai", err)
	}

	var payload struct {
		ID         string `json:"id"`
		RegionCode string `json:"regionCode"`
	}

	cls, decErr := resp.DecodeJSON(&payload)
	if cls.Blocked {
		return newResult("copilot", "Microsoft Copilot", "ai", StatusBlocked, "", cls.Detail)
	}
	if decErr != nil {
		if resp.StatusCode == 403 || resp.StatusCode == 451 {
			return newResult("copilot", "Microsoft Copilot", "ai", StatusBlocked, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
		}
		return newResult("copilot", "Microsoft Copilot", "ai", StatusUnexpected, "", decErr.Error())
	}

	region := strings.ToUpper(strings.TrimSpace(payload.RegionCode))
	if copilotRestrictedRegions[region] {
		return newResult("copilot", "Microsoft Copilot", "ai", StatusUnavailable, region, "Region restricted")
	}

	if resp.StatusCode == 200 && (region != "" || payload.ID != "") {
		return newResult("copilot", "Microsoft Copilot", "ai", StatusUnlocked, region, "")
	}

	if resp.StatusCode == 403 || resp.StatusCode == 451 {
		return newResult("copilot", "Microsoft Copilot", "ai", StatusBlocked, region, fmt.Sprintf("HTTP %d", resp.StatusCode))
	}
	return newResult("copilot", "Microsoft Copilot", "ai", StatusUnexpected, region, fmt.Sprintf("HTTP %d", resp.StatusCode))
}
