package checks

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const tiktokExploreURL = "https://www.tiktok.com/explore"

var (
	tiktokRegionRe    = regexp.MustCompile(`"region"\s*:\s*"([A-Z]{2})"`)
	tiktokNotFoundRe  = regexp.MustCompile(`/([a-z]{2})/notfound`)
)

// TikTokCheck tests TikTok regional availability (Unlocked / Douyin / Blocked).
func TikTokCheck() Check {
	return Check{
		ID:    "tiktok",
		Name:  "TikTok",
		Group: "global",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runTikTok(ctx, client, tiktokExploreURL)
		},
	}
}

func runTikTok(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.GetNoRedirect(ctx, targetURL, nil)
	if err != nil {
		return netErrorResult("tiktok", "TikTok", "global", err)
	}
	if cls := resp.Classify(); cls.Blocked {
		return newResult("tiktok", "TikTok", "global", StatusBlocked, "", cls.Detail)
	}

	locLower := strings.ToLower(resp.Location)
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if strings.Contains(locLower, "douyin.com") {
			return newResult("tiktok", "TikTok", "global", StatusUnavailable, "CN", "Douyin")
		}
		if strings.Contains(locLower, "notfound") {
			region := ""
			if m := tiktokNotFoundRe.FindStringSubmatch(locLower); len(m) == 2 {
				region = strings.ToUpper(m[1])
			}
			return newResult("tiktok", "TikTok", "global", StatusBlocked, region, "Region blocked")
		}
		// Follow redirect once if it's a normal locale redirect.
		resp, err = client.Get(ctx, targetURL, nil)
		if err != nil {
			return netErrorResult("tiktok", "TikTok", "global", err)
		}
		if cls := resp.Classify(); cls.Blocked {
			return newResult("tiktok", "TikTok", "global", StatusBlocked, "", cls.Detail)
		}
	}

	if resp.Header.Get("x-tt-system-error") != "" {
		return newResult("tiktok", "TikTok", "global", StatusBlocked, "", "Region/WAF blocked")
	}

	body := resp.BodyString()
	bodyLower := strings.ToLower(body)
	if strings.Contains(bodyLower, "slardarwaf") && !strings.Contains(body, `"region"`) {
		return newResult("tiktok", "TikTok", "global", StatusBlocked, "", "WAF challenge")
	}

	if m := tiktokRegionRe.FindStringSubmatch(body); len(m) == 2 {
		region := m[1]
		if region == "CN" {
			return newResult("tiktok", "TikTok", "global", StatusUnavailable, "CN", "Douyin")
		}
		return newResult("tiktok", "TikTok", "global", StatusUnlocked, region, "")
	}

	if resp.StatusCode == 200 && strings.Contains(bodyLower, "tiktok") {
		return newResult("tiktok", "TikTok", "global", StatusUnlocked, "", "")
	}
	if resp.StatusCode == 403 {
		return newResult("tiktok", "TikTok", "global", StatusBlocked, "", "HTTP 403")
	}
	return newResult("tiktok", "TikTok", "global", StatusUnexpected, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
}
