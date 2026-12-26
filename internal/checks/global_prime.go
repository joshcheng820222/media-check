package checks

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const primeVideoURL = "https://www.primevideo.com/"

var primeTerritoryRe = regexp.MustCompile(`"currentTerritory"\s*:\s*"([A-Z]{2})"`)

// PrimeVideoCheck tests Amazon Prime Video availability and detected territory.
func PrimeVideoCheck() Check {
	return Check{
		ID:    "prime",
		Name:  "Amazon Prime Video",
		Group: "global",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runPrimeVideo(ctx, client, primeVideoURL)
		},
	}
}

func runPrimeVideo(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, nil)
	if err != nil {
		return netErrorResult("prime", "Amazon Prime Video", "global", err)
	}
	if cls := resp.Classify(); cls.Blocked {
		return newResult("prime", "Amazon Prime Video", "global", StatusBlocked, "", cls.Detail)
	}
	if resp.StatusCode == 403 {
		return newResult("prime", "Amazon Prime Video", "global", StatusBlocked, "", "HTTP 403")
	}

	body := resp.BodyString()
	region := ""
	if m := primeTerritoryRe.FindStringSubmatch(body); len(m) == 2 {
		region = m[1]
	}

	bodyLower := strings.ToLower(body)
	if strings.Contains(bodyLower, "vpn or proxy") || strings.Contains(bodyLower, "http proxy service") {
		return newResult("prime", "Amazon Prime Video", "global", StatusBlocked, region, "VPN/Proxy Blocked")
	}
	if strings.Contains(bodyLower, "not available in your location") || strings.Contains(bodyLower, "service area restriction") {
		return newResult("prime", "Amazon Prime Video", "global", StatusUnavailable, region, "Region unavailable")
	}

	if resp.StatusCode == 200 {
		if region != "" {
			return newResult("prime", "Amazon Prime Video", "global", StatusUnlocked, region, "")
		}
		if strings.Contains(bodyLower, "primevideo") || strings.Contains(bodyLower, "prime video") {
			return newResult("prime", "Amazon Prime Video", "global", StatusUnlocked, "", "")
		}
		return newResult("prime", "Amazon Prime Video", "global", StatusUnexpected, "", "Territory not found")
	}

	return newResult("prime", "Amazon Prime Video", "global", StatusUnexpected, region, fmt.Sprintf("HTTP %d", resp.StatusCode))
}
