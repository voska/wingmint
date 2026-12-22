package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/voska/wingmint/internal/config"
	"github.com/voska/wingmint/internal/errfmt"
)

const (
	defaultTimeout = 30 * time.Second
	maxPagesSafety = 100
)

// Client talks to Wingmint's /api/v1 surface.
type Client struct {
	BaseURL    string
	Token      string
	UserAgent  string
	HTTPClient *http.Client
	Verbose    bool
	Stderr     io.Writer
}

// NewClient constructs a Client with safe defaults and redirect protections.
func NewClient(baseURL, token, version string, verbose bool, stderr io.Writer) *Client {
	return &Client{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		Token:     strings.TrimSpace(token),
		UserAgent: "wingmint-cli/" + version,
		HTTPClient: &http.Client{
			Timeout:       defaultTimeout,
			CheckRedirect: safeCheckRedirect,
		},
		Verbose: verbose,
		Stderr:  stderr,
	}
}

func safeCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errfmt.New(errfmt.ExitRetryable, "redirect_loop", "stopped after 10 redirects")
	}
	if len(via) > 0 {
		origin, err := config.URLOrigin(via[0].URL)
		target, targetErr := config.URLOrigin(req.URL)
		if err != nil || targetErr != nil || origin != target {
			return errfmt.Config("redirect blocked because the origin changed").
				WithHint("confirm the base URL before retrying")
		}
	}
	return nil
}

type problemDetail struct {
	Type        string              `json:"type"`
	Title       string              `json:"title"`
	Status      int                 `json:"status"`
	Detail      string              `json:"detail"`
	Code        string              `json:"code"`
	RequestID   string              `json:"request_id"`
	FieldErrors []errfmt.FieldError `json:"field_errors"`
}

// DoJSON performs an authenticated JSON request against /api/v1<path>.
func (c *Client) DoJSON(
	ctx context.Context,
	method string,
	path string,
	query url.Values,
	reqBody any,
	idempotencyKey string,
	out any,
) error {
	fullURL := c.BaseURL + "/api/v1" + path
	if len(query) > 0 {
		fullURL += "?" + query.Encode()
	}

	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return errfmt.Wrap(errfmt.ExitError, "failed to encode request body", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return errfmt.Wrap(errfmt.ExitConfig, "failed to construct request", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method == http.MethodPost || method == http.MethodPatch || method == http.MethodDelete {
		key := strings.TrimSpace(idempotencyKey)
		if key == "" {
			key = uuid.NewString()
		}
		req.Header.Set("Idempotency-Key", key)
	}

	if c.Verbose && c.Stderr != nil {
		// Never print Authorization header or token.
		_, _ = fmt.Fprintf(c.Stderr, "--> %s %s\n", method, fullURL)
	}

	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultTimeout, CheckRedirect: safeCheckRedirect}
	}
	resp, err := hc.Do(req)
	if err != nil {
		var ce *errfmt.Error
		if errors.As(err, &ce) {
			return ce
		}
		var netErr net.Error
		if errors.As(err, &netErr) {
			return errfmt.Wrap(errfmt.ExitRetryable, "network error contacting Wingmint API", err).
				WithHint("check connectivity and retry")
		}
		return errfmt.Wrap(errfmt.ExitRetryable, "request to Wingmint API failed", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return errfmt.Wrap(errfmt.ExitRetryable, "failed reading response body", err)
	}

	if c.Verbose && c.Stderr != nil {
		reqID := errfmt.Sanitize(resp.Header.Get("X-Request-Id"))
		_, _ = fmt.Fprintf(c.Stderr, "<-- %d %s (request_id=%s)\n", resp.StatusCode, path, reqID)
	}

	if resp.StatusCode >= 400 {
		return mapAPIError(resp.StatusCode, resp.Header.Get("X-Request-Id"), raw)
	}

	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return errfmt.Wrap(errfmt.ExitError, "unexpected JSON from Wingmint API", err)
		}
	}
	return nil
}

func mapAPIError(status int, headerReqID string, raw []byte) error {
	var pd problemDetail
	_ = json.Unmarshal(raw, &pd)

	msg := pd.Detail
	if msg == "" {
		msg = pd.Title
	}
	if msg == "" {
		msg = fmt.Sprintf("API returned HTTP %d", status)
	}
	reqID := pd.RequestID
	if reqID == "" {
		reqID = headerReqID
	}

	var exitCode int
	errType := pd.Code
	switch {
	case status == http.StatusUnauthorized:
		exitCode = errfmt.ExitAuth
		if errType == "" {
			errType = "authentication_invalid"
		}
	case status == http.StatusForbidden:
		exitCode = errfmt.ExitForbidden
		if errType == "" {
			errType = "permission_denied"
		}
	case status == http.StatusNotFound:
		exitCode = errfmt.ExitNotFound
		if errType == "" {
			errType = "resource_missing"
		}
	case status == http.StatusConflict:
		exitCode = errfmt.ExitDomain
		if errType == "" {
			errType = "conflict"
		}
	case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity:
		exitCode = errfmt.ExitUsage
		if errType == "" {
			errType = "validation_failed"
		}
	case status == http.StatusTooManyRequests:
		exitCode = errfmt.ExitRateLimit
		if errType == "" {
			errType = "rate_limited"
		}
	case status >= 500:
		exitCode = errfmt.ExitRetryable
		if errType == "" {
			errType = "internal_error"
		}
	default:
		exitCode = errfmt.ExitError
		if errType == "" {
			errType = "api_error"
		}
	}

	apiErr := errfmt.New(exitCode, errType, msg)
	if reqID != "" {
		apiErr = apiErr.WithRequestID(reqID)
	}
	if len(pd.FieldErrors) > 0 {
		apiErr = apiErr.WithFields(pd.FieldErrors)
	}
	if exitCode == errfmt.ExitAuth {
		apiErr = apiErr.WithHint("check your API key or run `wingmint auth login`")
	}
	return apiErr
}

// GetClub returns authenticated club metadata and caller identity.
func (c *Client) GetClub(ctx context.Context) (*Club, error) {
	var out Club
	if err := c.DoJSON(ctx, http.MethodGet, "/club", nil, nil, "", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListAll fetches one page (when all=false) or every cursor page (when all=true).
func ListAll[T any](
	ctx context.Context,
	c *Client,
	path string,
	query url.Values,
	limit int,
	all bool,
) (*ListEnvelope[T], error) {
	q := cloneValues(query)
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	} else if all {
		q.Set("limit", "100")
	}

	var first ListEnvelope[T]
	if err := c.DoJSON(ctx, http.MethodGet, path, q, nil, "", &first); err != nil {
		return nil, err
	}
	if !all || !first.HasMore || first.NextCursor == nil {
		return &first, nil
	}

	combined := first
	cursor := *first.NextCursor
	for page := 1; page < maxPagesSafety; page++ {
		nextQ := cloneValues(q)
		nextQ.Set("starting_after", cursor)
		var env ListEnvelope[T]
		if err := c.DoJSON(ctx, http.MethodGet, path, nextQ, nil, "", &env); err != nil {
			return nil, err
		}
		combined.Data = append(combined.Data, env.Data...)
		combined.HasMore = env.HasMore
		combined.NextCursor = env.NextCursor
		if !env.HasMore || env.NextCursor == nil {
			break
		}
		cursor = *env.NextCursor
	}
	return &combined, nil
}

// ResolveAircraftByTail resolves a tail number (case-insensitive) to an aircraft ID.
func (c *Client) ResolveAircraftByTail(ctx context.Context, tail string) (string, error) {
	want := strings.ToUpper(strings.TrimSpace(tail))
	if want == "" {
		return "", errfmt.Usage("--tail must not be empty")
	}
	list, err := ListAll[Aircraft](ctx, c, "/aircraft", nil, 100, true)
	if err != nil {
		return "", err
	}
	for _, ac := range list.Data {
		if strings.ToUpper(strings.TrimSpace(ac.TailNumber)) == want {
			return ac.ID, nil
		}
	}
	return "", errfmt.NotFound(fmt.Sprintf("aircraft with tail %q not found in club", want)).
		WithHint("run `wingmint aircraft list` to see available tails")
}

// ResolveMember resolves a member by name or email query, failing on 0 or ambiguous matches.
func (c *Client) ResolveMember(ctx context.Context, query string, requireInstructor bool) (*Member, error) {
	qText := strings.TrimSpace(query)
	if qText == "" {
		return nil, errfmt.Usage("member search query must not be empty")
	}
	params := url.Values{}
	params.Set("q", qText)
	if requireInstructor {
		params.Set("is_instructor", "true")
	}
	list, err := ListAll[Member](ctx, c, "/members", params, 50, false)
	if err != nil {
		return nil, err
	}
	if len(list.Data) == 0 {
		role := "member"
		if requireInstructor {
			role = "instructor"
		}
		return nil, errfmt.NotFound(fmt.Sprintf("no %s matching %q", role, qText)).
			WithHint("run `wingmint members list` to inspect club members")
	}
	if len(list.Data) == 1 {
		m := list.Data[0]
		return &m, nil
	}
	// Prefer exact email or exact case-insensitive full-name match when multiple partial matches exist.
	lower := strings.ToLower(qText)
	var exact []Member
	for _, m := range list.Data {
		if strings.ToLower(strings.TrimSpace(m.Email)) == lower ||
			strings.ToLower(strings.TrimSpace(m.Name)) == lower {
			exact = append(exact, m)
		}
	}
	if len(exact) == 1 {
		m := exact[0]
		return &m, nil
	}

	candidates := make([]string, 0, len(list.Data))
	for _, m := range list.Data {
		candidates = append(candidates, fmt.Sprintf("%s <%s> (%s)", errfmt.Sanitize(m.Name), errfmt.Sanitize(m.Email), errfmt.Sanitize(m.ID)))
	}
	return nil, errfmt.Usage(fmt.Sprintf("ambiguous member %q matches %d people: %s", qText, len(list.Data), strings.Join(candidates, ", "))).
		WithHint("pass the exact email or explicit --member-id / --instructor-id")
}

func cloneValues(in url.Values) url.Values {
	out := url.Values{}
	for k, vals := range in {
		cp := make([]string, len(vals))
		copy(cp, vals)
		out[k] = cp
	}
	return out
}
