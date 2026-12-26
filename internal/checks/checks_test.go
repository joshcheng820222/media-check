package checks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

func testClient() *httpclient.Client {
	return httpclient.New(httpclient.Options{
		Family:  httpclient.FamilyAuto,
		Timeout: 5 * time.Second,
	})
}

func TestDAZNCloudFront403AndValidJSON(t *testing.T) {
	t.Run("cloudfront 403 html", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Server", "CloudFront")
			w.Header().Set("X-Cache", "Error from cloudfront")
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`<!DOCTYPE HTML><HTML><HEAD><TITLE>ERROR: The request could not be satisfied</TITLE></HEAD><BODY>Request blocked.</BODY></HTML>`))
		}))
		defer srv.Close()

		res := runDAZN(context.Background(), testClient(), srv.URL)
		if res.Status != StatusBlocked {
			t.Fatalf("expected blocked, got %+v", res)
		}
		if res.Detail != "CloudFront 403" {
			t.Fatalf("expected CloudFront 403 detail, got %q", res.Detail)
		}
		if strings.Contains(res.Detail, "invalid character") {
			t.Fatalf("must never leak raw JSON error: %q", res.Detail)
		}
	})

	t.Run("cloudfront 403 json odata error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Server", "CloudFront")
			w.Header().Set("X-Cache", "Error from cloudfront")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"odata.error":{"code":132986,"message":{"lang":"en-US","value":"Security policy has been breached"}}}`))
		}))
		defer srv.Close()

		res := runDAZN(context.Background(), testClient(), srv.URL)
		if res.Status != StatusBlocked || res.Detail != "CloudFront 403" {
			t.Fatalf("expected blocked CloudFront 403, got %+v", res)
		}
	})

	t.Run("allowed json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Region":{"isAllowed":true,"GeolocatedCountry":"jp"}}`))
		}))
		defer srv.Close()

		res := runDAZN(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnlocked || res.Region != "JP" {
			t.Fatalf("expected unlocked JP, got %+v", res)
		}
	})

	t.Run("disallowed json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Region":{"isAllowed":false,"GeolocatedCountry":"hk","DisallowedReason":"Geoblocked"}}`))
		}))
		defer srv.Close()

		res := runDAZN(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnavailable || res.Region != "HK" {
			t.Fatalf("expected unavailable HK, got %+v", res)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{broken`))
		}))
		defer srv.Close()

		res := runDAZN(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnexpected {
			t.Fatalf("expected unexpected, got %+v", res)
		}
	})
}

func TestNetflixChecks(t *testing.T) {
	t.Run("full unlocked HK", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/title/70143836" {
				http.Redirect(w, r, "/hk-en/title/70143836", http.StatusMovedPermanently)
				return
			}
			w.WriteHeader(200)
			_, _ = w.Write([]byte("<html>Netflix</html>"))
		}))
		defer srv.Close()

		res := runNetflix(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnlocked || res.Region != "HK" || res.Detail != "Full" {
			t.Fatalf("expected Full HK, got %+v", res)
		}
	})

	t.Run("originals only US", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/title/70143836" {
				w.WriteHeader(404)
				return
			}
			w.WriteHeader(200)
			_, _ = w.Write([]byte("<html>Netflix Original</html>"))
		}))
		defer srv.Close()

		res := runNetflix(context.Background(), testClient(), srv.URL)
		if res.Status != StatusOriginals || res.Region != "US" {
			t.Fatalf("expected Originals US, got %+v", res)
		}
	})
}

func TestDisneyYouTubePrimeTikTokSpotify(t *testing.T) {
	t.Run("disney unlocked HK", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("physical-location", "HK")
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>Disney+</html>"))
		}))
		defer srv.Close()

		res := runDisney(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnlocked || res.Region != "HK" {
			t.Fatalf("expected Disney unlocked HK, got %+v", res)
		}
	})

	t.Run("youtube unlocked JP", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><script>var x={"countryCode":"JP"};</script>YouTube Premium</html>`))
		}))
		defer srv.Close()

		res := runYouTube(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnlocked || res.Region != "JP" {
			t.Fatalf("expected YouTube unlocked JP, got %+v", res)
		}
	})

	t.Run("prime unlocked HK", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html>{"currentTerritory":"HK"}</html>`))
		}))
		defer srv.Close()

		res := runPrimeVideo(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnlocked || res.Region != "HK" {
			t.Fatalf("expected Prime unlocked HK, got %+v", res)
		}
	})

	t.Run("tiktok hk notfound", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "https://www.tiktok.com/hk/notfound")
			w.WriteHeader(302)
		}))
		defer srv.Close()

		res := runTikTok(context.Background(), testClient(), srv.URL)
		if res.Status != StatusBlocked || res.Region != "HK" {
			t.Fatalf("expected TikTok blocked HK, got %+v", res)
		}
	})

	t.Run("spotify proxy blocked", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":320,"errors":{"generic_error":"You seem to be using a proxy service."}}`))
		}))
		defer srv.Close()

		res := runSpotify(context.Background(), testClient(), srv.URL)
		if res.Status != StatusBlocked || !strings.Contains(res.Detail, "Proxy") {
			t.Fatalf("expected Spotify proxy blocked, got %+v", res)
		}
	})
}

func TestAIServiceChecks(t *testing.T) {
	t.Run("openai unsupported", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"error":{"code":"unsupported_country_region_territory","message":"Country, region, or territory not supported"}}`))
		})
		mux.HandleFunc("/trace", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("loc=HK\n"))
		})
		srv := httptest.NewServer(mux)
		defer srv.Close()

		res := runOpenAI(context.Background(), testClient(), srv.URL+"/v1/models", srv.URL+"/trace")
		if res.Status != StatusUnsupported || res.Region != "HK" {
			t.Fatalf("expected OpenAI unsupported HK, got %+v", res)
		}
	})

	t.Run("openai unlocked US", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"code":"missing_bearer","message":"You didn't provide an API key."}}`))
		})
		mux.HandleFunc("/trace", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("loc=US\n"))
		})
		srv := httptest.NewServer(mux)
		defer srv.Close()

		res := runOpenAI(context.Background(), testClient(), srv.URL+"/v1/models", srv.URL+"/trace")
		if res.Status != StatusUnlocked || res.Region != "US" {
			t.Fatalf("expected OpenAI unlocked US, got %+v", res)
		}
	})

	t.Run("claude unsupported redirect", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "https://claude.com/app-unavailable-in-region#_")
			w.WriteHeader(302)
		})
		mux.HandleFunc("/trace", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("loc=HK\n"))
		})
		srv := httptest.NewServer(mux)
		defer srv.Close()

		res := runClaude(context.Background(), testClient(), srv.URL+"/login", "", srv.URL+"/trace")
		if res.Status != StatusUnsupported || res.Region != "HK" {
			t.Fatalf("expected Claude unsupported HK, got %+v", res)
		}
	})

	t.Run("claude cf challenge fallback to api", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Server", "cloudflare")
			w.Header().Set("Cf-Mitigated", "challenge")
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`<!DOCTYPE html><title>Just a moment...</title>`))
		})
		mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"type":"authentication_error","message":"x-api-key header is required"}}`))
		})
		mux.HandleFunc("/trace", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("loc=US\n"))
		})
		srv := httptest.NewServer(mux)
		defer srv.Close()

		res := runClaude(context.Background(), testClient(), srv.URL+"/login", srv.URL+"/api", srv.URL+"/trace")
		if res.Status != StatusUnlocked || res.Region != "US" {
			t.Fatalf("expected Claude unlocked US via API fallback, got %+v", res)
		}
	})

	t.Run("gemini unsupported HKG", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html>2,1,200,"HKG",null,BardChatUi</html>`))
		}))
		defer srv.Close()

		res := runGemini(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnsupported || res.Region != "HK" {
			t.Fatalf("expected Gemini unsupported HK, got %+v", res)
		}
	})

	t.Run("gemini unlocked USA", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html>2,1,200,"USA",45631641,null,true,BardChatUi</html>`))
		}))
		defer srv.Close()

		res := runGemini(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnlocked || res.Region != "US" {
			t.Fatalf("expected Gemini unlocked US, got %+v", res)
		}
	})

	t.Run("copilot unlocked HK", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"abc","regionCode":"HK"}`))
		}))
		defer srv.Close()

		res := runCopilot(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnlocked || res.Region != "HK" {
			t.Fatalf("expected Copilot unlocked HK, got %+v", res)
		}
	})

	t.Run("perplexity unlocked session", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}))
		defer srv.Close()

		res := runPerplexity(context.Background(), testClient(), srv.URL, "")
		if res.Status != StatusUnlocked {
			t.Fatalf("expected Perplexity unlocked, got %+v", res)
		}
	})

	t.Run("grok unlocked 401", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"code":"unauthenticated:no-credentials","error":"No credentials presented."}`))
		}))
		defer srv.Close()

		res := runGrok(context.Background(), testClient(), srv.URL)
		if res.Status != StatusUnlocked {
			t.Fatalf("expected Grok unlocked, got %+v", res)
		}
	})
}

func TestResolveGroups(t *testing.T) {
	groups, err := ResolveGroups("")
	if err != nil || len(groups) != 2 || groups[0].ID != "global" || groups[1].ID != "ai" {
		t.Fatalf("unexpected default groups: %+v err=%v", groups, err)
	}

	all, err := ResolveGroups("all")
	if err != nil || len(all) < 7 {
		t.Fatalf("expected all groups, got len=%d err=%v", len(all), err)
	}

	if _, err := ResolveGroups("global,nonexistent"); err == nil {
		t.Fatalf("expected error for unknown group")
	}
}
