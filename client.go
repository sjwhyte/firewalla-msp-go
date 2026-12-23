package firewalla

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const Version = "0.6.0"

// DefaultMaxResponseBodyBytes is the default maximum response body size
// (in bytes) the client will read. Responses larger than this fail with
// an error rather than consuming unbounded memory.
const DefaultMaxResponseBodyBytes int64 = 32 * 1024 * 1024 // 32 MiB

type Client struct {
	domain               string
	token                string
	baseURL              *url.URL
	httpClient           *http.Client
	userAgent            string
	maxResponseBodyBytes int64

	Boxes       *BoxesService
	Devices     *DevicesService
	Alarms      *AlarmsService
	Flows       *FlowsService
	Rules       *RulesService
	TargetLists *TargetListsService
	Stats       *StatsService
	Trends      *TrendsService
}

type Option func(*Client) error

// WithHTTPClient overrides the underlying *http.Client used for requests.
// This is the primary extension point for adding retry middleware, custom
// timeouts, proxies, or alternative transports.
//
// Note: when you supply your own http.Client (or its Transport), you take
// over TLS policy. The library makes no attempt to enforce a minimum TLS
// version, validate certificates, or override Transport settings on a
// caller-provided client; the defaults from net/http are used otherwise.
// Do not pass a Transport with InsecureSkipVerify enabled unless you have
// a specific reason and understand the implications.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) error {
		if h == nil {
			return errors.New("firewalla: WithHTTPClient: nil http.Client")
		}
		c.httpClient = h
		return nil
	}
}

func WithBaseURL(raw string) Option {
	return func(c *Client) error {
		u, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("firewalla: WithBaseURL: %w", err)
		}
		c.baseURL = u
		return nil
	}
}

func WithUserAgent(ua string) Option {
	return func(c *Client) error {
		if ua == "" {
			return errors.New("firewalla: WithUserAgent: empty user agent")
		}
		c.userAgent = ua
		return nil
	}
}

// WithMaxResponseBodyBytes caps how many bytes the client will read from any
// MSP response. Responses larger than n bytes fail with an error rather than
// consuming unbounded memory. Default is DefaultMaxResponseBodyBytes (32 MiB).
func WithMaxResponseBodyBytes(n int64) Option {
	return func(c *Client) error {
		if n <= 0 {
			return errors.New("firewalla: WithMaxResponseBodyBytes: must be positive")
		}
		c.maxResponseBodyBytes = n
		return nil
	}
}

func NewClient(domain, token string, opts ...Option) (*Client, error) {
	// Trim surrounding whitespace to forgive copy-paste artifacts (a trailing
	// newline on a token pulled from a shell heredoc, for example). The
	// emptiness check below catches whitespace-only inputs.
	domain = strings.TrimSpace(domain)
	token = strings.TrimSpace(token)

	if domain == "" {
		return nil, errors.New("firewalla: domain is required")
	}
	if token == "" {
		return nil, errors.New("firewalla: token is required")
	}
	if strings.Contains(domain, "://") {
		return nil, fmt.Errorf("firewalla: domain must not contain protocol prefix: %q", domain)
	}
	if strings.HasSuffix(domain, "/") {
		return nil, fmt.Errorf("firewalla: domain must not have trailing slash: %q", domain)
	}

	base, err := url.Parse("https://" + domain + "/v2")
	if err != nil {
		return nil, fmt.Errorf("firewalla: invalid domain: %w", err)
	}

	c := &Client{
		domain:               domain,
		token:                token,
		baseURL:              base,
		httpClient:           &http.Client{Timeout: 30 * time.Second},
		userAgent:            "firewalla-msp-go/" + Version,
		maxResponseBodyBytes: DefaultMaxResponseBodyBytes,
	}

	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}

	c.Boxes = &BoxesService{client: c}
	c.Devices = &DevicesService{client: c}
	c.Alarms = &AlarmsService{client: c}
	c.Flows = &FlowsService{client: c}
	c.Rules = &RulesService{client: c}
	c.TargetLists = &TargetListsService{client: c}
	c.Stats = &StatsService{client: c}
	c.Trends = &TrendsService{client: c}
	return c, nil
}

// do executes an HTTP request against the MSP API.
//
// path is appended to baseURL (must start with "/"). It is taken as already
// escaped, so callers must url.PathEscape any ids they put in it.
// query, body, and out are all optional. If body is non-nil it is JSON-encoded.
// On non-2xx, returns *APIError. On 2xx with out != nil, decodes JSON into out.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	u := *c.baseURL
	// Set both forms of the path. Assigning the escaped path to Path alone
	// would make URL.String escape it a second time.
	rawPath := c.baseURL.EscapedPath() + path
	decoded, err := url.PathUnescape(rawPath)
	if err != nil {
		return fmt.Errorf("firewalla: build request path: %w", err)
	}
	u.Path, u.RawPath = decoded, rawPath
	if query != nil {
		u.RawQuery = query.Encode()
	}

	var bodyReader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("firewalla: marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), bodyReader)
	if err != nil {
		return fmt.Errorf("firewalla: build request: %w", err)
	}
	req.Header.Set("Authorization", "Token "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	// Bound the response read so a misbehaving or hostile server cannot
	// exhaust client memory. We read one byte past the limit to detect
	// overflow rather than silently truncating.
	limit := c.maxResponseBodyBytes
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return fmt.Errorf("firewalla: read response: %w", err)
	}
	if int64(len(raw)) > limit {
		return fmt.Errorf("firewalla: response body exceeds %d byte limit", limit)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		ae := &APIError{
			HTTPStatus: resp.StatusCode,
			Body:       raw,
			Method:     method,
			URL:        u.EscapedPath(),
			RequestID:  resp.Header.Get("X-Request-Id"),
		}
		ae.Code, ae.Message = parseErrorBody(raw)
		return ae
	}

	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("firewalla: decode response: %w", err)
		}
	}
	return nil
}

// parseErrorBody pulls the code and message out of an error response. The
// fields may be at the top level or nested under "error", and "error" may
// instead be a plain message string. Anything else yields empty strings;
// APIError.Body still holds the raw response.
func parseErrorBody(raw []byte) (code, message string) {
	var top struct {
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Error   json.RawMessage `json:"error"`
	}
	// A type mismatch in one field still leaves the others decoded.
	_ = json.Unmarshal(raw, &top)
	code, message = top.Code, top.Message

	var text string
	var nested struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(top.Error, &text) != nil {
		_ = json.Unmarshal(top.Error, &nested)
		text = nested.Message
	}
	if code == "" {
		code = nested.Code
	}
	if message == "" {
		message = text
	}
	return code, message
}

// Service placeholders. Methods and fields are added in their own files.
type BoxesService struct{ client *Client }
type DevicesService struct{ client *Client }
type AlarmsService struct{ client *Client }
type FlowsService struct{ client *Client }
type RulesService struct{ client *Client }
type TargetListsService struct{ client *Client }
type StatsService struct{ client *Client }
type TrendsService struct{ client *Client }
