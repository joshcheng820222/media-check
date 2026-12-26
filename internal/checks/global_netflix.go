package checks

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const (
	netflixBaseURL      = "https://www.netflix.com"
	netflixLicensedID   = "70143836" // Breaking Bad (non-original / licensed catalog)
	netflixOriginalID   = "80018499" // Netflix Original
	netflixOriginalAlt  = "81280792" // Fallback title
)

var netflixLocaleRe = regexp.MustCompile(`^/([a-z]{2})(?:-[a-z0-9]+)?/title/`)

// NetflixCheck tests Netflix Full vs Originals Only vs Blocked/Unavailable.
func NetflixCheck() Check {
	return Check{
		ID:    "netflix",
		Name:  "Netflix",
		Group: "global",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runNetflix(ctx, client, netflixBaseURL)
		},
	}
}

func runNetflix(ctx context.Context, client *httpclient.Client, baseURL string) Result {
	base := strings.TrimRight(baseURL, "/")

	// 1. Check non-original licensed title first.
	resp, err := client.Get(ctx, base+"/title/"+netflixLicensedID, nil)
	if err != nil {
		return netErrorResult("netflix", "Netflix", "global", err)
	}
	if cls := resp.Classify(); cls.Blocked {
		return newResult("netflix", "Netflix", "global", StatusBlocked, "", cls.Detail)
	}

	if resp.StatusCode == 200 {
		region := extractNetflixRegion(resp.FinalURL)
		return newResult("netflix", "Netflix", "global", StatusUnlocked, region, "Full")
	}

	if resp.StatusCode == 403 {
		return newResult("netflix", "Netflix", "global", StatusBlocked, "", "HTTP 403")
	}

	// 2. Licensed title unavailable (e.g., 404); check Netflix Original title.
	origResp, err := client.Get(ctx, base+"/title/"+netflixOriginalID, nil)
	if err != nil {
		return netErrorResult("netflix", "Netflix", "global", err)
	}
	if cls := origResp.Classify(); cls.Blocked {
		return newResult("netflix", "Netflix", "global", StatusBlocked, "", cls.Detail)
	}
	if origResp.StatusCode == 200 {
		region := extractNetflixRegion(origResp.FinalURL)
		return newResult("netflix", "Netflix", "global", StatusOriginals, region, "Originals Only")
	}
	if origResp.StatusCode == 403 {
		return newResult("netflix", "Netflix", "global", StatusBlocked, "", "HTTP 403")
	}
	if origResp.StatusCode == 404 {
		return newResult("netflix", "Netflix", "global", StatusBlocked, "", "Unavailable / IP Blocked")
	}
	return newResult("netflix", "Netflix", "global", StatusUnexpected, "", fmt.Sprintf("HTTP %d", origResp.StatusCode))
}

func extractNetflixRegion(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	path := strings.ToLower(u.Path)
	if m := netflixLocaleRe.FindStringSubmatch(path); len(m) == 2 {
		return strings.ToUpper(m[1])
	}
	if strings.HasPrefix(path, "/title/") {
		return "US"
	}
	return ""
}
