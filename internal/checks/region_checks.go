package checks

import (
	"context"
	"fmt"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const (
	bilibiliHKURL = "https://api.bilibili.com/pgc/player/web/playurl?avid=18281381&cid=29892777&qn=0&type=&otype=json&ep_id=183799&fourk=1&fnver=0&fnval=16&module=bangumi"
	bilibiliTWURL = "https://api.bilibili.com/pgc/player/web/playurl?avid=50762638&cid=100279344&qn=0&type=&otype=json&ep_id=268176&fourk=1&fnver=0&fnval=16&module=bangumi"
	mytvSuperURL  = "https://www.mytvsuper.com/api/auth/getSession/self/"
	abemaURL      = "https://api.abema.io/v1/ip/check?device=android"
	mewatchURL    = "https://cdn.mewatch.sg/api/items/97098/videos?delivery=stream,progressive&ff=idp,ldp,rpt,cd&lang=en&resolution=External&segments=all"
	huluURL       = "https://www.hulu.com/"
)

// BilibiliHKCheck tests Bilibili HK/MO/TW anime licensing.
func BilibiliHKCheck() Check {
	return Check{
		ID:    "bilibili_hk",
		Name:  "Bilibili HK/MO/TW",
		Group: "hk",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runBilibili(ctx, client, "bilibili_hk", "Bilibili HK/MO/TW", "hk", "HK", bilibiliHKURL)
		},
	}
}

// BilibiliTWCheck tests Bilibili Taiwan-exclusive anime licensing.
func BilibiliTWCheck() Check {
	return Check{
		ID:    "bilibili_tw",
		Name:  "Bilibili TW",
		Group: "tw",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runBilibili(ctx, client, "bilibili_tw", "Bilibili TW", "tw", "TW", bilibiliTWURL)
		},
	}
}

func runBilibili(ctx context.Context, client *httpclient.Client, id, name, group, region, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, map[string]string{
		"Accept": "application/json",
	})
	if err != nil {
		return netErrorResult(id, name, group, err)
	}
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	cls, decErr := resp.DecodeJSON(&payload)
	if cls.Blocked {
		return newResult(id, name, group, StatusBlocked, "", cls.Detail)
	}
	if decErr != nil {
		return newResult(id, name, group, StatusUnexpected, "", decErr.Error())
	}
	if payload.Code == 0 {
		return newResult(id, name, group, StatusUnlocked, region, "")
	}
	if payload.Code == -10403 {
		return newResult(id, name, group, StatusUnavailable, "", "Geo-restricted")
	}
	return newResult(id, name, group, StatusUnexpected, "", fmt.Sprintf("code=%d", payload.Code))
}

// MyTVSuperCheck tests Hong Kong myTV SUPER availability.
func MyTVSuperCheck() Check {
	return Check{
		ID:    "mytvsuper",
		Name:  "myTV SUPER",
		Group: "hk",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runMyTVSuper(ctx, client, mytvSuperURL)
		},
	}
}

func runMyTVSuper(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, map[string]string{"Accept": "application/json"})
	if err != nil {
		return netErrorResult("mytvsuper", "myTV SUPER", "hk", err)
	}
	var payload struct {
		Region           int    `json:"region"`
		CountryCode      string `json:"country_code"`
		SupportedCountry bool   `json:"supported_country"`
	}
	cls, decErr := resp.DecodeJSON(&payload)
	if cls.Blocked {
		return newResult("mytvsuper", "myTV SUPER", "hk", StatusBlocked, "", cls.Detail)
	}
	if decErr != nil {
		return newResult("mytvsuper", "myTV SUPER", "hk", StatusUnexpected, "", decErr.Error())
	}
	cc := strings.ToUpper(strings.TrimSpace(payload.CountryCode))
	if payload.Region == 1 || payload.SupportedCountry {
		if cc == "" {
			cc = "HK"
		}
		return newResult("mytvsuper", "myTV SUPER", "hk", StatusUnlocked, cc, "")
	}
	return newResult("mytvsuper", "myTV SUPER", "hk", StatusUnavailable, cc, "Geo-restricted")
}

// AbemaCheck tests Japan Abema TV availability.
func AbemaCheck() Check {
	return Check{
		ID:    "abema",
		Name:  "Abema TV",
		Group: "jp",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runAbema(ctx, client, abemaURL)
		},
	}
}

func runAbema(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, map[string]string{"Accept": "application/json"})
	if err != nil {
		return netErrorResult("abema", "Abema TV", "jp", err)
	}
	var payload struct {
		ISOCountryCode string `json:"isoCountryCode"`
		Message        string `json:"message"`
	}
	cls, decErr := resp.DecodeJSON(&payload)
	if cls.Blocked {
		return newResult("abema", "Abema TV", "jp", StatusBlocked, "", cls.Detail)
	}
	if decErr != nil {
		if resp.StatusCode == 403 {
			return newResult("abema", "Abema TV", "jp", StatusBlocked, "", "HTTP 403")
		}
		return newResult("abema", "Abema TV", "jp", StatusUnexpected, "", decErr.Error())
	}

	cc := strings.ToUpper(strings.TrimSpace(payload.ISOCountryCode))
	if cc == "JP" {
		return newResult("abema", "Abema TV", "jp", StatusUnlocked, "JP", "")
	}
	if strings.EqualFold(payload.Message, "anonymous_ip") {
		return newResult("abema", "Abema TV", "jp", StatusBlocked, cc, "VPN/Proxy Blocked")
	}
	if resp.StatusCode == 403 {
		return newResult("abema", "Abema TV", "jp", StatusBlocked, cc, "HTTP 403")
	}
	return newResult("abema", "Abema TV", "jp", StatusUnavailable, cc, "Overseas")
}

// MeWatchCheck tests Singapore meWATCH availability.
func MeWatchCheck() Check {
	return Check{
		ID:    "mewatch",
		Name:  "meWATCH",
		Group: "sg",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runMeWatch(ctx, client, mewatchURL)
		},
	}
}

func runMeWatch(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, map[string]string{"Accept": "application/json"})
	if err != nil {
		return netErrorResult("mewatch", "meWATCH", "sg", err)
	}
	if cls := resp.Classify(); cls.Blocked {
		return newResult("mewatch", "meWATCH", "sg", StatusBlocked, "", cls.Detail)
	}
	if resp.StatusCode == 200 {
		return newResult("mewatch", "meWATCH", "sg", StatusUnlocked, "SG", "")
	}
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	_, decErr := resp.DecodeJSON(&payload)
	if decErr == nil && (payload.Code == 8002 || strings.Contains(strings.ToLower(payload.Message), "location")) {
		return newResult("mewatch", "meWATCH", "sg", StatusUnavailable, "", "Geo-restricted")
	}
	if resp.StatusCode == 403 {
		return newResult("mewatch", "meWATCH", "sg", StatusBlocked, "", "HTTP 403")
	}
	return newResult("mewatch", "meWATCH", "sg", StatusUnexpected, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
}

// HuluCheck tests US Hulu availability.
func HuluCheck() Check {
	return Check{
		ID:    "hulu",
		Name:  "Hulu",
		Group: "us",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runHulu(ctx, client, huluURL)
		},
	}
}

func runHulu(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.GetNoRedirect(ctx, targetURL, nil)
	if err != nil {
		return netErrorResult("hulu", "Hulu", "us", err)
	}
	if cls := resp.Classify(); cls.Blocked {
		return newResult("hulu", "Hulu", "us", StatusBlocked, "", cls.Detail)
	}
	geo := strings.ToUpper(strings.TrimSpace(resp.Header.Get("x-aka-user-geo")))
	if resp.StatusCode == 200 && (geo == "" || geo == "US") {
		return newResult("hulu", "Hulu", "us", StatusUnlocked, "US", "")
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		locLower := strings.ToLower(resp.Location)
		if strings.Contains(locLower, "disneyplus.com") || (geo != "" && geo != "US") {
			return newResult("hulu", "Hulu", "us", StatusUnavailable, geo, "US only")
		}
		if strings.Contains(locLower, "hulu.com") {
			return newResult("hulu", "Hulu", "us", StatusUnlocked, "US", "")
		}
	}
	if resp.StatusCode == 403 {
		return newResult("hulu", "Hulu", "us", StatusBlocked, geo, "HTTP 403")
	}
	return newResult("hulu", "Hulu", "us", StatusUnexpected, geo, fmt.Sprintf("HTTP %d", resp.StatusCode))
}
