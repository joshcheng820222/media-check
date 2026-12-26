package httpclient

import (
	"net/http"
	"strings"
	"testing"
)

func TestClassifyCloudFront403HTML(t *testing.T) {
	resp := &Response{
		StatusCode:  403,
		ContentType: "text/html",
		Header: http.Header{
			"Server":  []string{"CloudFront"},
			"X-Cache": []string{"Error from cloudfront"},
			"Via":     []string{"1.1 abc.cloudfront.net (CloudFront)"},
		},
		Body: []byte(`<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01 Transitional//EN">
<HTML><HEAD><TITLE>ERROR: The request could not be satisfied</TITLE></HEAD>
<BODY><H1>403 ERROR</H1><H2>The request could not be satisfied.</H2>Request blocked.</BODY></HTML>`),
	}

	cls := resp.Classify()
	if !cls.Blocked {
		t.Fatalf("expected Blocked=true, got %+v", cls)
	}
	if cls.Kind != KindCloudFrontBlocked {
		t.Fatalf("expected KindCloudFrontBlocked, got %s", cls.Kind)
	}
	if cls.Detail != "CloudFront 403" {
		t.Fatalf("expected detail 'CloudFront 403', got %q", cls.Detail)
	}

	var out map[string]any
	decCls, err := resp.DecodeJSON(&out)
	if err != nil {
		t.Fatalf("expected nil error on CloudFront 403 block (never raw JSON error), got %v", err)
	}
	if !decCls.Blocked || decCls.Detail != "CloudFront 403" {
		t.Fatalf("expected blocked CloudFront 403 classification, got %+v", decCls)
	}
}

func TestClassifyCloudflareChallenge(t *testing.T) {
	resp := &Response{
		StatusCode:  403,
		ContentType: "text/html; charset=UTF-8",
		Header: http.Header{
			"Server":       []string{"cloudflare"},
			"Cf-Mitigated": []string{"challenge"},
			"Cf-Ray":       []string{"a6feb4ef99fed84a-HKG"},
		},
		Body: []byte(`<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>challenges.cloudflare.com</body></html>`),
	}

	cls := resp.Classify()
	if !cls.Blocked || cls.Kind != KindCloudflareChallenge {
		t.Fatalf("expected KindCloudflareChallenge blocked, got %+v", cls)
	}
	if cls.Detail != "Cloudflare Challenge" {
		t.Fatalf("expected detail 'Cloudflare Challenge', got %q", cls.Detail)
	}

	var out map[string]any
	decCls, err := resp.DecodeJSON(&out)
	if err != nil {
		t.Fatalf("expected nil error on Cloudflare challenge, got %v", err)
	}
	if !decCls.Blocked {
		t.Fatalf("expected decCls.Blocked=true")
	}
}

func TestDecodeJSONMalformedAndUnexpected(t *testing.T) {
	t.Run("malformed json", func(t *testing.T) {
		resp := &Response{
			StatusCode:  200,
			ContentType: "application/json",
			Body:        []byte(`{"broken": `),
		}
		var out map[string]any
		cls, err := resp.DecodeJSON(&out)
		if err == nil {
			t.Fatalf("expected error for malformed JSON")
		}
		if cls.Blocked {
			t.Fatalf("expected Blocked=false for malformed JSON")
		}
		if !strings.Contains(err.Error(), "malformed JSON") {
			t.Fatalf("expected clean malformed JSON error, got %q", err.Error())
		}
	})

	t.Run("unexpected HTML on 200", func(t *testing.T) {
		resp := &Response{
			StatusCode:  200,
			ContentType: "text/html; charset=utf-8",
			Body:        []byte(`<!DOCTYPE html><html><body>Login required</body></html>`),
		}
		var out map[string]any
		_, err := resp.DecodeJSON(&out)
		if err == nil {
			t.Fatalf("expected error for HTML response")
		}
		if strings.Contains(err.Error(), "invalid character '<'") {
			t.Fatalf("must not leak raw json syntax error, got %q", err.Error())
		}
		if !strings.Contains(err.Error(), "unexpected HTML response") {
			t.Fatalf("expected clean HTML error, got %q", err.Error())
		}
	})

	t.Run("valid json", func(t *testing.T) {
		resp := &Response{
			StatusCode:  200,
			ContentType: "application/json; charset=utf-8",
			Body:        []byte(`{"ok":true,"region":"JP"}`),
		}
		var out struct {
			OK     bool   `json:"ok"`
			Region string `json:"region"`
		}
		cls, err := resp.DecodeJSON(&out)
		if err != nil || cls.Blocked {
			t.Fatalf("expected valid JSON decode, got cls=%+v err=%v", cls, err)
		}
		if !out.OK || out.Region != "JP" {
			t.Fatalf("unexpected decoded payload: %+v", out)
		}
	})
}
