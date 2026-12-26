package checks

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const youtubePremiumURL = "https://www.youtube.com/premium"

var (
	ytCountryCodeRe = regexp.MustCompile(`"countryCode"\s*:\s*"([A-Z]{2})"`)
	ytGLParamRe     = regexp.MustCompile(`"GL"\s*,\s*"value"\s*:\s*"([A-Z]{2})"`)
)

// YouTubeCheck tests YouTube Premium availability and exit country.
func YouTubeCheck() Check {
	return Check{
		ID:    "youtube",
		Name:  "YouTube Premium",
		Group: "global",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runYouTube(ctx, client, youtubePremiumURL)
		},
	}
}

func runYouTube(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, map[string]string{
		"Accept-Language": "en-US,en;q=0.9",
	})
	if err != nil {
		return netErrorResult("youtube", "YouTube Premium", "global", err)
	}
	if cls := resp.Classify(); cls.Blocked {
		return newResult("youtube", "YouTube Premium", "global", StatusBlocked, "", cls.Detail)
	}
	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		return newResult("youtube", "YouTube Premium", "global", StatusBlocked, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
	}

	finalLower := strings.ToLower(resp.FinalURL)
	if strings.Contains(finalLower, "google.cn") {
		return newResult("youtube", "YouTube Premium", "global", StatusUnavailable, "CN", "Redirected to CN")
	}

	body := resp.BodyString()
	region := ""
	if m := ytCountryCodeRe.FindStringSubmatch(body); len(m) == 2 {
		region = m[1]
	} else if m := ytGLParamRe.FindStringSubmatch(body); len(m) == 2 {
		region = m[1]
	}

	if region == "CN" {
		return newResult("youtube", "YouTube Premium", "global", StatusUnavailable, "CN", "Not available in CN")
	}

	bodyLower := strings.ToLower(body)
	if strings.Contains(bodyLower, "premium is not available in your country") ||
		strings.Contains(bodyLower, "youtube premium is not available") {
		return newResult("youtube", "YouTube Premium", "global", StatusUnavailable, region, "Not available")
	}

	if resp.StatusCode == 200 {
		if region != "" || strings.Contains(bodyLower, "youtube premium") {
			return newResult("youtube", "YouTube Premium", "global", StatusUnlocked, region, "")
		}
		return newResult("youtube", "YouTube Premium", "global", StatusUnexpected, "", "Unrecognized response")
	}

	return newResult("youtube", "YouTube Premium", "global", StatusUnexpected, region, fmt.Sprintf("HTTP %d", resp.StatusCode))
}
