package checks

import (
	"context"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const (
	daznStartupURL     = "https://startup.core.indazn.com/misl/v5/Startup"
	daznStartupPayload = `{"LandingPageKey":"generic","Languages":"en-US","Platform":"web","PlatformAttributes":{},"Manufacturer":"","PromoCode":"","Version":"2"}`
)

// DAZNCheck tests DAZN availability via its Startup API, classifying CloudFront 403
// HTML responses cleanly as blocked instead of emitting raw JSON parse errors.
func DAZNCheck() Check {
	return Check{
		ID:    "dazn",
		Name:  "DAZN",
		Group: "global",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runDAZN(ctx, client, daznStartupURL)
		},
	}
}

func runDAZN(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Post(ctx, targetURL, "application/json", []byte(daznStartupPayload), map[string]string{
		"Accept": "application/json",
	})
	if err != nil {
		return netErrorResult("dazn", "DAZN", "global", err)
	}

	var payload struct {
		Region struct {
			IsAllowed             bool   `json:"isAllowed"`
			GeolocatedCountry     string `json:"GeolocatedCountry"`
			GeolocatedCountryName string `json:"GeolocatedCountryName"`
			DisallowedReason      string `json:"DisallowedReason"`
		} `json:"Region"`
		ODataError *struct {
			Code    int `json:"code"`
			Message struct {
				Value string `json:"value"`
			} `json:"message"`
		} `json:"odata.error"`
	}

	cls, decErr := resp.DecodeJSON(&payload)
	if cls.Blocked {
		return newResult("dazn", "DAZN", "global", StatusBlocked, "", cls.Detail)
	}
	if decErr != nil {
		if resp.StatusCode == 403 {
			return newResult("dazn", "DAZN", "global", StatusBlocked, "", "HTTP 403")
		}
		return newResult("dazn", "DAZN", "global", StatusUnexpected, "", decErr.Error())
	}

	region := strings.ToUpper(strings.TrimSpace(payload.Region.GeolocatedCountry))
	if payload.Region.IsAllowed {
		return newResult("dazn", "DAZN", "global", StatusUnlocked, region, "")
	}

	detail := strings.TrimSpace(payload.Region.DisallowedReason)
	if resp.StatusCode == 403 {
		if detail == "" {
			if strings.Contains(resp.HeaderLower("Server"), "cloudfront") ||
				strings.Contains(resp.HeaderLower("X-Cache"), "cloudfront") {
				detail = "CloudFront 403"
			} else if payload.ODataError != nil && strings.TrimSpace(payload.ODataError.Message.Value) != "" {
				detail = strings.TrimSpace(payload.ODataError.Message.Value)
			} else {
				detail = "HTTP 403"
			}
		}
		return newResult("dazn", "DAZN", "global", StatusBlocked, region, detail)
	}
	if detail == "" {
		detail = "Not allowed"
	}
	return newResult("dazn", "DAZN", "global", StatusUnavailable, region, detail)
}
