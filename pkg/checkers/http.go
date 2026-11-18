package checkers

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

const maxHTTPBodyBytes int64 = 1 << 20

var httpSchema = json.RawMessage(`{
  "type":"object",
  "title":"HTTP check",
  "description":"Checks an HTTP or HTTPS endpoint.",
  "properties":{
    "url":{"type":"string","format":"uri","title":"URL"},
    "method":{"type":"string","enum":["GET","HEAD","POST"],"default":"GET","title":"Method"},
    "headers":{"type":"object","title":"Headers","additionalProperties":{"type":"string"}},
    "body":{"type":"string","default":"","title":"Body"},
    "expected_status":{"type":"array","title":"Expected status codes","items":{"type":"integer","minimum":100,"maximum":599},"default":[200]},
    "body_contains":{"type":"string","default":"","title":"Body contains"},
    "body_regex":{"type":"string","default":"","title":"Body regex"},
    "follow_redirects":{"type":"boolean","default":true,"title":"Follow redirects"},
    "skip_tls_verify":{"type":"boolean","default":false,"title":"Skip TLS verification"}
  },
  "required":["url"],
  "additionalProperties":false
}`)

type httpConfig struct {
	URL             string            `json:"url"`
	Method          string            `json:"method"`
	Headers         map[string]string `json:"headers"`
	Body            string            `json:"body"`
	ExpectedStatus  []int             `json:"expected_status"`
	BodyContains    string            `json:"body_contains"`
	BodyRegex       string            `json:"body_regex"`
	FollowRedirects *bool             `json:"follow_redirects"`
	SkipTLSVerify   bool              `json:"skip_tls_verify"`
}

// HTTPChecker checks HTTP and HTTPS endpoints.
type HTTPChecker struct {
	guard *Guard
}

// NewHTTPChecker creates an HTTP checker. A nil guard uses the secure default policy.
func NewHTTPChecker(guard *Guard) *HTTPChecker {
	if guard == nil {
		guard = NewGuard(false)
	}
	return &HTTPChecker{guard: guard}
}

func (c *HTTPChecker) Type() string { return "http" }

func (c *HTTPChecker) DisplayName() string { return "HTTP" }

func (c *HTTPChecker) Description() string { return "Checks an HTTP or HTTPS endpoint." }

func (c *HTTPChecker) Schema() json.RawMessage { return append(json.RawMessage(nil), httpSchema...) }

func (c *HTTPChecker) Validate(config json.RawMessage) error {
	if err := validateSchema(c.Schema(), config); err != nil {
		return err
	}
	parsed, err := parseHTTPConfig(config)
	if err != nil {
		return err
	}
	if _, err := regexp.Compile(parsed.BodyRegex); parsed.BodyRegex != "" && err != nil {
		return fmt.Errorf("body_regex is invalid: %w", err)
	}
	return nil
}

func (c *HTTPChecker) Check(ctx context.Context, config json.RawMessage) (Result, error) {
	if err := c.Validate(config); err != nil {
		return Result{}, err
	}
	parsed, err := parseHTTPConfig(config)
	if err != nil {
		return Result{}, err
	}
	parsedURL := parsed.url()
	if err := c.guard.CheckHost(ctx, parsedURL.Hostname()); err != nil {
		return downResult("blocked_address"), nil
	}

	followRedirects := true
	if parsed.FollowRedirects != nil {
		followRedirects = *parsed.FollowRedirects
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = c.guard.dialContext
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: parsed.SkipTLSVerify} // #nosec G402 -- monitor configuration explicitly opts into this behavior.
	client := &http.Client{Transport: transport}
	if !followRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	} else {
		client.CheckRedirect = func(request *http.Request, _ []*http.Request) error {
			if err := c.guard.CheckHost(request.Context(), request.URL.Hostname()); err != nil {
				return err
			}
			return nil
		}
	}

	request, err := http.NewRequestWithContext(ctx, parsed.Method, parsed.URL, strings.NewReader(parsed.Body))
	if err != nil {
		return Result{}, fmt.Errorf("create HTTP request: %w", err)
	}
	for name, value := range parsed.Headers {
		request.Header.Set(name, value)
	}

	startedAt := time.Now()
	response, err := client.Do(request)
	latency := time.Since(startedAt)
	if err != nil {
		return Result{Status: StatusDown, Latency: latency, Err: classifyNetworkError(err), Metadata: map[string]any{}}, nil
	}
	defer response.Body.Close()

	metadata := map[string]any{
		"status_code": response.StatusCode,
		"final_url":   response.Request.URL.String(),
		"redirects":   redirectCount(response),
	}
	if response.TLS != nil && len(response.TLS.PeerCertificates) > 0 {
		metadata["tls_expiry_days"] = int(time.Until(response.TLS.PeerCertificates[0].NotAfter).Hours() / 24)
	}
	if !slices.Contains(parsed.ExpectedStatus, response.StatusCode) {
		return Result{Status: StatusDown, Latency: latency, Err: "unexpected_status", Metadata: metadata}, nil
	}
	if parsed.BodyContains == "" && parsed.BodyRegex == "" {
		return Result{Status: StatusUp, Latency: latency, Metadata: metadata}, nil
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxHTTPBodyBytes+1))
	if err != nil {
		return Result{}, fmt.Errorf("read HTTP response: %w", err)
	}
	if int64(len(body)) > maxHTTPBodyBytes {
		return Result{Status: StatusDown, Latency: latency, Err: "body_too_large", Metadata: metadata}, nil
	}
	if parsed.BodyContains != "" && !strings.Contains(string(body), parsed.BodyContains) {
		return Result{Status: StatusDown, Latency: latency, Err: "body_mismatch", Metadata: metadata}, nil
	}
	if parsed.BodyRegex != "" {
		expression, compileErr := regexp.Compile(parsed.BodyRegex)
		if compileErr != nil {
			return Result{}, fmt.Errorf("compile body regex: %w", compileErr)
		}
		if !expression.Match(body) {
			return Result{Status: StatusDown, Latency: latency, Err: "body_mismatch", Metadata: metadata}, nil
		}
	}
	return Result{Status: StatusUp, Latency: latency, Metadata: metadata}, nil
}

func parseHTTPConfig(raw json.RawMessage) (httpConfig, error) {
	var config httpConfig
	if err := decodeConfig(raw, &config); err != nil {
		return httpConfig{}, err
	}
	parsedURL, err := url.Parse(config.URL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return httpConfig{}, fmt.Errorf("url must be an absolute HTTP or HTTPS URL")
	}
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return httpConfig{}, fmt.Errorf("url scheme must be HTTP or HTTPS")
	}
	config.URL = parsedURL.String()
	if config.Method == "" {
		config.Method = http.MethodGet
	}
	if len(config.ExpectedStatus) == 0 {
		config.ExpectedStatus = []int{http.StatusOK}
	}
	return config, nil
}

func (c httpConfig) url() *url.URL {
	parsed, _ := url.Parse(c.URL)
	return parsed
}

func redirectCount(response *http.Response) int {
	count := 0
	for request := response.Request; request != nil && request.Response != nil; request = request.Response.Request {
		count++
	}
	return count
}

func downResult(reason string) Result {
	return Result{Status: StatusDown, Err: reason, Metadata: map[string]any{}}
}

func classifyNetworkError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns_error"
	}
	if errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(strings.ToLower(err.Error()), "actively refused") || strings.Contains(strings.ToLower(err.Error()), "connection refused") {
		return "connection_refused"
	}
	var tlsErr tls.RecordHeaderError
	if errors.As(err, &tlsErr) || strings.Contains(strings.ToLower(err.Error()), "tls") {
		return "tls_error"
	}
	return "connection_error"
}
