package httpclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Family constrains outbound dialing to IPv4, IPv6, or system default.
type Family string

const (
	FamilyAuto Family = "auto"
	FamilyIPv4 Family = "ipv4"
	FamilyIPv6 Family = "ipv6"
)

const (
	DefaultUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	DefaultAcceptLanguage = "en-US,en;q=0.9"
	DefaultMaxBodyBytes   = 4 * 1024 * 1024 // 4 MiB bounded read
)

// Client is a shared HTTP client with forced IP family dialing, strict timeouts,
// bounded reads, and response classification.
type Client struct {
	family       Family
	timeout      time.Duration
	maxBodyBytes int64
	userAgent    string
	httpClient   *http.Client
	noRedir      *http.Client
}

// Options configures a Client.
type Options struct {
	Family       Family
	Timeout      time.Duration
	MaxBodyBytes int64
	UserAgent    string
	Transport    http.RoundTripper // Optional override for testing
}

// New creates a new Client with bounded timeouts and optional IPv4/IPv6 dialing.
func New(opts Options) *Client {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	maxBody := opts.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = DefaultMaxBodyBytes
	}
	ua := opts.UserAgent
	if ua == "" {
		ua = DefaultUserAgent
	}
	family := opts.Family
	if family == "" {
		family = FamilyAuto
	}

	transport := opts.Transport
	if transport == nil {
		transport = newTransport(family, timeout)
	}

	follow := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			return nil
		},
	}

	noRedir := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &Client{
		family:       family,
		timeout:      timeout,
		maxBodyBytes: maxBody,
		userAgent:    ua,
		httpClient:   follow,
		noRedir:      noRedir,
	}
}

func newTransport(family Family, timeout time.Duration) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   minDuration(timeout, 5*time.Second),
		KeepAlive: 30 * time.Second,
	}
	network := "tcp"
	switch family {
	case FamilyIPv4:
		network = "tcp4"
	case FamilyIPv6:
		network = "tcp6"
	}

	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   minDuration(timeout, 5*time.Second),
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

// Family returns the configured address family.
func (c *Client) Family() Family {
	return c.family
}

// Timeout returns the configured request timeout.
func (c *Client) Timeout() time.Duration {
	return c.timeout
}

// RequestOptions customizes an individual request.
type RequestOptions struct {
	Method          string
	URL             string
	Headers         map[string]string
	Body            []byte
	FollowRedirects *bool
}

// Response captures the bounded HTTP response with metadata for classification.
type Response struct {
	StatusCode  int
	Header      http.Header
	Body        []byte
	FinalURL    string
	Location    string
	ContentType string
	Truncated   bool
	Duration    time.Duration
}

// Do executes an HTTP request with default browser headers and bounded body read.
func (c *Client) Do(ctx context.Context, opts RequestOptions) (*Response, error) {
	method := opts.Method
	if method == "" {
		method = http.MethodGet
	}

	var bodyReader io.Reader
	if len(opts.Body) > 0 {
		bodyReader = bytes.NewReader(opts.Body)
	}

	req, err := http.NewRequestWithContext(ctx, method, opts.URL, bodyReader)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept-Language", DefaultAcceptLanguage)
	req.Header.Set("Accept", "*/*")
	for k, v := range opts.Headers {
		req.Header.Set(k, v)
	}

	hc := c.httpClient
	if opts.FollowRedirects != nil && !*opts.FollowRedirects {
		hc = c.noRedir
	}

	start := time.Now()
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, c.maxBodyBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	truncated := false
	if int64(len(raw)) > c.maxBodyBytes {
		raw = raw[:c.maxBodyBytes]
		truncated = true
	}

	finalURL := opts.URL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return &Response{
		StatusCode:  resp.StatusCode,
		Header:      resp.Header.Clone(),
		Body:        raw,
		FinalURL:    finalURL,
		Location:    resp.Header.Get("Location"),
		ContentType: resp.Header.Get("Content-Type"),
		Truncated:   truncated,
		Duration:    time.Since(start),
	}, nil
}

// Get performs a GET request following redirects.
func (c *Client) Get(ctx context.Context, rawURL string, headers map[string]string) (*Response, error) {
	return c.Do(ctx, RequestOptions{
		Method:  http.MethodGet,
		URL:     rawURL,
		Headers: headers,
	})
}

// GetNoRedirect performs a GET request without following redirects.
func (c *Client) GetNoRedirect(ctx context.Context, rawURL string, headers map[string]string) (*Response, error) {
	f := false
	return c.Do(ctx, RequestOptions{
		Method:          http.MethodGet,
		URL:             rawURL,
		Headers:         headers,
		FollowRedirects: &f,
	})
}

// Post performs a POST request following redirects.
func (c *Client) Post(ctx context.Context, rawURL string, contentType string, body []byte, headers map[string]string) (*Response, error) {
	h := make(map[string]string, len(headers)+1)
	for k, v := range headers {
		h[k] = v
	}
	if contentType != "" {
		h["Content-Type"] = contentType
	}
	return c.Do(ctx, RequestOptions{
		Method:  http.MethodPost,
		URL:     rawURL,
		Headers: h,
		Body:    body,
	})
}

// BodyString returns the response body as a string.
func (r *Response) BodyString() string {
	if r == nil {
		return ""
	}
	return string(r.Body)
}

// HeaderLower returns the lowercase value of a response header.
func (r *Response) HeaderLower(key string) string {
	if r == nil || r.Header == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(r.Header.Get(key)))
}
