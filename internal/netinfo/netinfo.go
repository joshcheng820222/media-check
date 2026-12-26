package netinfo

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

// Info describes the detected egress IP and network metadata for one address family.
type Info struct {
	Family    httpclient.Family `json:"family"`
	Available bool              `json:"available"`
	IP        string            `json:"ip,omitempty"`
	ASN       string            `json:"asn,omitempty"`
	ISP       string            `json:"isp,omitempty"`
	Prefix    string            `json:"prefix,omitempty"`
	Country   string            `json:"country,omitempty"`
	Colo      string            `json:"colo,omitempty"`
	Warp      string            `json:"warp,omitempty"`
	Error     string            `json:"error,omitempty"`
}

// Endpoints allows overriding upstream URLs in tests.
type Endpoints struct {
	TraceURL    string
	FallbackIP  string
	RIPEBaseURL string
	IPInfoBase  string
}

// DefaultEndpoints returns production lookup endpoints.
func DefaultEndpoints() Endpoints {
	return Endpoints{
		TraceURL:    "https://www.cloudflare.com/cdn-cgi/trace",
		FallbackIP:  "https://api64.ipify.org?format=json",
		RIPEBaseURL: "https://stat.ripe.net/data/prefix-overview/data.json?resource=",
		IPInfoBase:  "https://ipinfo.io/",
	}
}

// Detect resolves the egress IP and enriches it with ASN, ISP, prefix, and country.
func Detect(ctx context.Context, client *httpclient.Client, ep *Endpoints) Info {
	cfg := DefaultEndpoints()
	if ep != nil {
		if ep.TraceURL != "" {
			cfg.TraceURL = ep.TraceURL
		}
		if ep.FallbackIP != "" {
			cfg.FallbackIP = ep.FallbackIP
		}
		if ep.RIPEBaseURL != "" {
			cfg.RIPEBaseURL = ep.RIPEBaseURL
		}
		if ep.IPInfoBase != "" {
			cfg.IPInfoBase = ep.IPInfoBase
		}
	}

	info := Info{
		Family: client.Family(),
	}

	// Step 1: Resolve egress IP via Cloudflare trace, with ipify fallback.
	if err := detectTrace(ctx, client, cfg.TraceURL, &info); err != nil {
		if fbErr := detectIPify(ctx, client, cfg.FallbackIP, &info); fbErr != nil {
			info.Available = false
			info.Error = simplifyNetErr(err)
			return info
		}
	}

	info.Available = true

	// Step 2: Enrich ASN / ISP / Prefix via RIPEstat (primary).
	enrichRIPE(ctx, client, cfg.RIPEBaseURL, &info)

	// Step 3: Fallback to ipinfo.io if ASN, ISP, or Country is still missing.
	if info.ASN == "" || info.ISP == "" || info.Country == "" {
		enrichIPInfo(ctx, client, cfg.IPInfoBase, &info)
	}

	return info
}

func detectTrace(ctx context.Context, client *httpclient.Client, traceURL string, info *Info) error {
	resp, err := client.Get(ctx, traceURL, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("trace HTTP %d", resp.StatusCode)
	}
	kv := ParseTrace(resp.BodyString())
	ip := strings.TrimSpace(kv["ip"])
	if ip == "" {
		return fmt.Errorf("trace missing ip")
	}
	info.IP = ip
	if loc := strings.ToUpper(strings.TrimSpace(kv["loc"])); loc != "" && loc != "XX" {
		info.Country = loc
	}
	info.Colo = strings.TrimSpace(kv["colo"])
	if w := strings.TrimSpace(kv["warp"]); w != "" && w != "off" {
		info.Warp = w
	}
	return nil
}

func detectIPify(ctx context.Context, client *httpclient.Client, fallbackURL string, info *Info) error {
	resp, err := client.Get(ctx, fallbackURL, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("ipify HTTP %d", resp.StatusCode)
	}
	var payload struct {
		IP string `json:"ip"`
	}
	cls, err := resp.DecodeJSON(&payload)
	if err != nil || cls.Blocked || strings.TrimSpace(payload.IP) == "" {
		return fmt.Errorf("ipify invalid response")
	}
	info.IP = strings.TrimSpace(payload.IP)
	return nil
}

func enrichRIPE(ctx context.Context, client *httpclient.Client, baseURL string, info *Info) {
	if info.IP == "" {
		return
	}
	resp, err := client.Get(ctx, baseURL+url.QueryEscape(info.IP), nil)
	if err != nil || resp.StatusCode != 200 {
		return
	}
	var payload struct {
		Status string `json:"status"`
		Data   struct {
			Resource string `json:"resource"`
			ASNs     []struct {
				ASN    int    `json:"asn"`
				Holder string `json:"holder"`
			} `json:"asns"`
		} `json:"data"`
	}
	cls, err := resp.DecodeJSON(&payload)
	if err != nil || cls.Blocked {
		return
	}
	if payload.Data.Resource != "" {
		info.Prefix = payload.Data.Resource
	}
	if len(payload.Data.ASNs) > 0 {
		first := payload.Data.ASNs[0]
		if first.ASN > 0 {
			info.ASN = fmt.Sprintf("AS%d", first.ASN)
		}
		if h := strings.TrimSpace(first.Holder); h != "" {
			info.ISP = cleanHolder(h)
		}
	}
}

func enrichIPInfo(ctx context.Context, client *httpclient.Client, baseURL string, info *Info) {
	if info.IP == "" {
		return
	}
	target := strings.TrimRight(baseURL, "/") + "/" + url.PathEscape(info.IP) + "/json"
	resp, err := client.Get(ctx, target, nil)
	if err != nil || resp.StatusCode != 200 {
		return
	}
	var payload struct {
		Country string `json:"country"`
		Org     string `json:"org"`
	}
	cls, err := resp.DecodeJSON(&payload)
	if err != nil || cls.Blocked {
		return
	}
	if info.Country == "" && payload.Country != "" {
		info.Country = strings.ToUpper(strings.TrimSpace(payload.Country))
	}
	if org := strings.TrimSpace(payload.Org); org != "" {
		parts := strings.SplitN(org, " ", 2)
		if info.ASN == "" && len(parts) > 0 && strings.HasPrefix(strings.ToUpper(parts[0]), "AS") {
			info.ASN = strings.ToUpper(parts[0])
		}
		if info.ISP == "" {
			if len(parts) == 2 {
				info.ISP = strings.TrimSpace(parts[1])
			} else {
				info.ISP = org
			}
		}
	}
}

// ParseTrace parses Cloudflare's key=value /cdn-cgi/trace payload.
func ParseTrace(body string) map[string]string {
	res := make(map[string]string, 16)
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok {
			res[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return res
}

func cleanHolder(holder string) string {
	// RIPEstat often returns "SHORT - Full Org Name"; keep it concise and readable.
	holder = strings.TrimSpace(holder)
	if parts := strings.SplitN(holder, " - ", 2); len(parts) == 2 {
		right := strings.TrimSpace(parts[1])
		if right != "" {
			return right
		}
	}
	return holder
}

func simplifyNetErr(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if strings.Contains(s, "network is unreachable") || strings.Contains(s, "no route to host") {
		return "network unreachable"
	}
	if strings.Contains(s, "context deadline exceeded") || strings.Contains(s, "Client.Timeout") {
		return "timeout"
	}
	if strings.Contains(s, "no such host") {
		return "DNS lookup failed"
	}
	return s
}
