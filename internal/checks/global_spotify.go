package checks

import (
	"context"
	"fmt"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const (
	spotifySignupURL  = "https://spclient.wg.spotify.com/signup/public/v1/account"
	spotifySignupBody = "birth_day=11&birth_month=11&birth_year=1999&collect_personal_info=undefined&creation_flow=&creation_point=https%3A%2F%2Fwww.spotify.com%2F&displayname=test&gender=male&iagree=1&key=a1e486e2729f46d6bb368d6b2bcda326&platform=www&referrer=&send-email=0&thirdpartyemail=0&identifier_token=AgE6TUhRoW22"
)

// SpotifyCheck tests Spotify availability and detects proxy/VPN blocks cleanly.
func SpotifyCheck() Check {
	return Check{
		ID:    "spotify",
		Name:  "Spotify",
		Group: "global",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runSpotify(ctx, client, spotifySignupURL)
		},
	}
}

func runSpotify(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Post(ctx, targetURL, "application/x-www-form-urlencoded", []byte(spotifySignupBody), map[string]string{
		"Accept": "application/json",
	})
	if err != nil {
		return netErrorResult("spotify", "Spotify", "global", err)
	}

	var payload struct {
		Status  int    `json:"status"`
		Country string `json:"country"`
		Errors  struct {
			GenericError string `json:"generic_error"`
		} `json:"errors"`
	}

	cls, decErr := resp.DecodeJSON(&payload)
	if cls.Blocked {
		return newResult("spotify", "Spotify", "global", StatusBlocked, "", cls.Detail)
	}
	if decErr != nil {
		if resp.StatusCode == 403 {
			return newResult("spotify", "Spotify", "global", StatusBlocked, "", "HTTP 403")
		}
		return newResult("spotify", "Spotify", "global", StatusUnexpected, "", decErr.Error())
	}

	region := strings.ToUpper(strings.TrimSpace(payload.Country))
	genErrLower := strings.ToLower(payload.Errors.GenericError)

	if payload.Status == 320 || strings.Contains(genErrLower, "proxy") || strings.Contains(genErrLower, "vpn") {
		return newResult("spotify", "Spotify", "global", StatusBlocked, region, "Proxy/VPN Blocked")
	}
	if payload.Status == 301 || strings.Contains(genErrLower, "not available") || strings.Contains(genErrLower, "country") {
		return newResult("spotify", "Spotify", "global", StatusUnavailable, region, "Region unavailable")
	}

	// Status 311 (email/validation error) or 100 indicates signup service accepted the IP/region.
	if payload.Status == 311 || payload.Status == 100 || region != "" {
		return newResult("spotify", "Spotify", "global", StatusUnlocked, region, "")
	}

	if resp.StatusCode == 403 {
		return newResult("spotify", "Spotify", "global", StatusBlocked, region, "HTTP 403")
	}

	return newResult("spotify", "Spotify", "global", StatusUnexpected, region, fmt.Sprintf("status=%d (HTTP %d)", payload.Status, resp.StatusCode))
}
