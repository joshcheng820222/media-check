package netinfo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/joshcheng820222/media-check/internal/httpclient"
)

func TestDetectPrimaryRIPE(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/trace", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ip=216.236.61.26\nloc=HK\ncolo=HKG\nwarp=off\n"))
	})
	mux.HandleFunc("/ripe", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","data":{"resource":"216.236.61.0/24","asns":[{"asn":36002,"holder":"GOMAMI - GoMami Networks"}]}}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := httpclient.New(httpclient.Options{
		Family:  httpclient.FamilyIPv4,
		Timeout: 5 * time.Second,
	})

	info := Detect(context.Background(), client, &Endpoints{
		TraceURL:    srv.URL + "/trace",
		FallbackIP:  srv.URL + "/ipify",
		RIPEBaseURL: srv.URL + "/ripe?resource=",
		IPInfoBase:  srv.URL + "/ipinfo/",
	})

	if !info.Available {
		t.Fatalf("expected Available=true, got %+v", info)
	}
	if info.IP != "216.236.61.26" || info.Country != "HK" || info.ASN != "AS36002" || info.ISP != "GoMami Networks" || info.Prefix != "216.236.61.0/24" {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestDetectFallbackIPifyAndIPInfo(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/trace", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(503)
	})
	mux.HandleFunc("/ipify", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"1.2.3.4"}`))
	})
	mux.HandleFunc("/ripe", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	})
	mux.HandleFunc("/ipinfo/1.2.3.4/json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ip":"1.2.3.4","country":"US","org":"AS15169 Google LLC"}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := httpclient.New(httpclient.Options{
		Family:  httpclient.FamilyIPv4,
		Timeout: 5 * time.Second,
	})

	info := Detect(context.Background(), client, &Endpoints{
		TraceURL:    srv.URL + "/trace",
		FallbackIP:  srv.URL + "/ipify",
		RIPEBaseURL: srv.URL + "/ripe?resource=",
		IPInfoBase:  srv.URL + "/ipinfo/",
	})

	if !info.Available {
		t.Fatalf("expected Available=true, got %+v", info)
	}
	if info.IP != "1.2.3.4" || info.Country != "US" || info.ASN != "AS15169" || info.ISP != "Google LLC" {
		t.Fatalf("unexpected fallback info: %+v", info)
	}
}
