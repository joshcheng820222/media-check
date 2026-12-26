package checks

import (
	"context"
	"fmt"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const disneyBaseURL = "https://www.disneyplus.com/"

var disneyUnsupportedRegions = map[string]bool{
	"CN": true,
	"RU": true,
	"BY": true,
	"KP": true,
	"IR": true,
	"SY": true,
	"CU": true,
}

// DisneyCheck tests Disney+ regional availability and detects CDN/WAF blocks.
func DisneyCheck() Check {
	return Check{
		ID:    "disney",
		Name:  "Disney+",
		Group: "global",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runDisney(ctx, client, disneyBaseURL)
		},
	}
}

func runDisney(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, nil)
	if err != nil {
		return netErrorResult("disney", "Disney+", "global", err)
	}
	if cls := resp.Classify(); cls.Blocked {
		return newResult("disney", "Disney+", "global", StatusBlocked, "", cls.Detail)
	}

	if resp.StatusCode == 403 {
		return newResult("disney", "Disney+", "global", StatusBlocked, "", "HTTP 403")
	}

	// Disney+ Nexus edge sets physical-location and region headers.
	region := strings.ToUpper(strings.TrimSpace(resp.Header.Get("physical-location")))
	if region == "" {
		region = strings.ToUpper(strings.TrimSpace(resp.Header.Get("region")))
	}

	finalLower := strings.ToLower(resp.FinalURL)
	bodyLower := strings.ToLower(resp.BodyString())

	if strings.Contains(finalLower, "unavailable") ||
		strings.Contains(bodyLower, "disney+ is not available in your region") ||
		strings.Contains(bodyLower, "sorry, disney+ is not available") ||
		strings.Contains(bodyLower, "not available in your country") {
		return newResult("disney", "Disney+", "global", StatusUnavailable, region, "Region unavailable")
	}

	if disneyUnsupportedRegions[region] {
		return newResult("disney", "Disney+", "global", StatusUnavailable, region, "Region unavailable")
	}

	if resp.StatusCode == 200 {
		if region != "" || strings.Contains(bodyLower, "disneyplus") || strings.Contains(bodyLower, "disney+") {
			return newResult("disney", "Disney+", "global", StatusUnlocked, region, "")
		}
		return newResult("disney", "Disney+", "global", StatusUnexpected, region, "Unrecognized page")
	}

	return newResult("disney", "Disney+", "global", StatusUnexpected, region, fmt.Sprintf("HTTP %d", resp.StatusCode))
}
