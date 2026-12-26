package checks

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

const geminiAppURL = "https://gemini.google.com/app"

var geminiCountryRe = regexp.MustCompile(`2,1,200,"([A-Z]{3})"`)

var geminiUnsupportedRegions = map[string]bool{
	"CN": true,
	"HK": true,
	"MO": true,
	"RU": true,
	"BY": true,
	"IR": true,
	"KP": true,
	"SY": true,
	"CU": true,
}

var iso3ToISO2 = map[string]string{
	"AFG": "AF", "ARE": "AE", "ARG": "AR", "AUS": "AU", "AUT": "AT",
	"BEL": "BE", "BGR": "BG", "BLR": "BY", "BRA": "BR", "CAN": "CA",
	"CHE": "CH", "CHL": "CL", "CHN": "CN", "COL": "CO", "CUB": "CU",
	"CZE": "CZ", "DEU": "DE", "DNK": "DK", "EGY": "EG", "ESP": "ES",
	"EST": "EE", "FIN": "FI", "FRA": "FR", "GBR": "GB", "GRC": "GR",
	"HKG": "HK", "HRV": "HR", "HUN": "HU", "IDN": "ID", "IND": "IN",
	"IRL": "IE", "IRN": "IR", "ISL": "IS", "ISR": "IL", "ITA": "IT",
	"JPN": "JP", "KAZ": "KZ", "KOR": "KR", "LTU": "LT", "LUX": "LU",
	"LVA": "LV", "MAC": "MO", "MEX": "MX", "MYS": "MY", "NGA": "NG",
	"NLD": "NL", "NOR": "NO", "NZL": "NZ", "PAK": "PK", "PER": "PE",
	"PHL": "PH", "POL": "PL", "PRK": "KP", "PRT": "PT", "ROU": "RO",
	"RUS": "RU", "SAU": "SA", "SGP": "SG", "SVK": "SK", "SVN": "SI",
	"SWE": "SE", "SYR": "SY", "THA": "TH", "TUR": "TR", "TWN": "TW",
	"UKR": "UA", "USA": "US", "VNM": "VN", "ZAF": "ZA",
}

// GeminiCheck tests Google Gemini availability and detected region.
func GeminiCheck() Check {
	return Check{
		ID:    "gemini",
		Name:  "Google Gemini",
		Group: "ai",
		Run: func(ctx context.Context, client *httpclient.Client) Result {
			return runGemini(ctx, client, geminiAppURL)
		},
	}
}

func runGemini(ctx context.Context, client *httpclient.Client, targetURL string) Result {
	resp, err := client.Get(ctx, targetURL, nil)
	if err != nil {
		return netErrorResult("gemini", "Google Gemini", "ai", err)
	}
	if cls := resp.Classify(); cls.Blocked {
		return newResult("gemini", "Google Gemini", "ai", StatusBlocked, "", cls.Detail)
	}
	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		return newResult("gemini", "Google Gemini", "ai", StatusBlocked, "", fmt.Sprintf("HTTP %d", resp.StatusCode))
	}

	finalLower := strings.ToLower(resp.FinalURL)
	if strings.Contains(finalLower, "google.com/sorry") {
		return newResult("gemini", "Google Gemini", "ai", StatusBlocked, "", "Google CAPTCHA")
	}

	body := resp.BodyString()
	region := ""
	if m := geminiCountryRe.FindStringSubmatch(body); len(m) == 2 {
		if iso2, ok := iso3ToISO2[m[1]]; ok {
			region = iso2
		} else {
			region = m[1]
		}
	}

	bodyLower := strings.ToLower(body)
	if strings.Contains(finalLower, "/unavailable") ||
		strings.Contains(bodyLower, "gemini isn't currently supported in your country") ||
		strings.Contains(bodyLower, "not supported in your country") ||
		strings.Contains(bodyLower, "not available in your country") {
		return newResult("gemini", "Google Gemini", "ai", StatusUnsupported, region, "Region not supported")
	}

	// Explicit availability flag (legacy/current) wins when present.
	if strings.Contains(body, "45631641,null,true") {
		return newResult("gemini", "Google Gemini", "ai", StatusUnlocked, region, "")
	}

	if geminiUnsupportedRegions[region] {
		return newResult("gemini", "Google Gemini", "ai", StatusUnsupported, region, "Region not supported")
	}

	if resp.StatusCode == 200 && (strings.Contains(body, "BardChatUi") || region != "") {
		return newResult("gemini", "Google Gemini", "ai", StatusUnlocked, region, "")
	}

	return newResult("gemini", "Google Gemini", "ai", StatusUnexpected, region, fmt.Sprintf("HTTP %d", resp.StatusCode))
}
