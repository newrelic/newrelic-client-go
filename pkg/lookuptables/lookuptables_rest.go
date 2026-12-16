package lookuptables

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	maxResponseBytes = 16 << 20
	maxAttempts      = 3
)

type sleepFunc func(context.Context, time.Duration) error

// CreateLookupTable stores a new table. It fails, for which IsAlreadyExists is
// true, when the account already has a table with that name.
func (a *LookupTables) CreateLookupTable(accountID int, name string, input LookupTableInput) (*LookupTable, error) {
	return a.CreateLookupTableWithContext(context.Background(), accountID, name, input)
}

// CreateLookupTableWithContext is the context-aware variant of CreateLookupTable.
func (a *LookupTables) CreateLookupTableWithContext(ctx context.Context, accountID int, name string, input LookupTableInput) (*LookupTable, error) {
	return a.upload(ctx, http.MethodPost, accountID, name, input)
}

// UpdateLookupTable replaces a table as a whole: the content is the new CSV,
// a nil description clears the stored one, and the table's GUID changes. It
// fails, for which IsNotFound is true, when there is no such table.
func (a *LookupTables) UpdateLookupTable(accountID int, name string, input LookupTableInput) (*LookupTable, error) {
	return a.UpdateLookupTableWithContext(context.Background(), accountID, name, input)
}

// UpdateLookupTableWithContext is the context-aware variant of UpdateLookupTable.
func (a *LookupTables) UpdateLookupTableWithContext(ctx context.Context, accountID int, name string, input LookupTableInput) (*LookupTable, error) {
	return a.upload(ctx, http.MethodPut, accountID, name, input)
}

// GetLookupTable returns the description and bookkeeping details of a table.
// GetLookupTableCSV returns its content.
func (a *LookupTables) GetLookupTable(accountID int, name string) (*LookupTable, error) {
	return a.GetLookupTableWithContext(context.Background(), accountID, name)
}

// GetLookupTableWithContext is the context-aware variant of GetLookupTable.
func (a *LookupTables) GetLookupTableWithContext(ctx context.Context, accountID int, name string) (*LookupTable, error) {
	path, err := a.tablePath(accountID, name)
	if err != nil {
		return nil, err
	}

	var table LookupTable
	if err := a.do(ctx, http.MethodGet, path, "application/json", nil, &table); err != nil {
		return nil, err
	}

	return &table, nil
}

// GetLookupTableCSV returns the content of a table as the service writes it:
// the same cell text that was uploaded, in the service's CSV formatting.
func (a *LookupTables) GetLookupTableCSV(accountID int, name string) (string, error) {
	return a.GetLookupTableCSVWithContext(context.Background(), accountID, name)
}

// GetLookupTableCSVWithContext is the context-aware variant of GetLookupTableCSV.
func (a *LookupTables) GetLookupTableCSVWithContext(ctx context.Context, accountID int, name string) (string, error) {
	path, err := a.tablePath(accountID, name)
	if err != nil {
		return "", err
	}

	var csv rawBody
	if err := a.do(ctx, http.MethodGet, path, "text/csv", nil, &csv); err != nil {
		return "", err
	}

	return string(csv), nil
}

// ListLookupTables returns the details of every table of an account, without their content.
func (a *LookupTables) ListLookupTables(accountID int) ([]LookupTable, error) {
	return a.ListLookupTablesWithContext(context.Background(), accountID)
}

// ListLookupTablesWithContext is the context-aware variant of ListLookupTables.
func (a *LookupTables) ListLookupTablesWithContext(ctx context.Context, accountID int) ([]LookupTable, error) {
	if accountID < 1 {
		return nil, fmt.Errorf("lookuptables: a valid account ID is required")
	}
	base, err := a.baseURL()
	if err != nil {
		return nil, err
	}

	var payload rawBody
	if err := a.do(ctx, http.MethodGet, base+"/accounts/"+strconv.Itoa(accountID), "application/json", nil, &payload); err != nil {
		return nil, err
	}

	// The service wraps the list in {"summaries": [...]}; its documentation shows a bare array.
	var wrapped struct {
		Summaries []LookupTable `json:"summaries"`
	}
	if err := json.Unmarshal(payload, &wrapped); err == nil {
		return wrapped.Summaries, nil
	}
	var bare []LookupTable
	if err := json.Unmarshal(payload, &bare); err != nil {
		return nil, fmt.Errorf("lookuptables: decoding the list of tables: %w", err)
	}

	return bare, nil
}

// DeleteLookupTable removes a table and returns its details as they were. It
// fails, for which IsNotFound is true, when there is no such table.
func (a *LookupTables) DeleteLookupTable(accountID int, name string) (*LookupTable, error) {
	return a.DeleteLookupTableWithContext(context.Background(), accountID, name)
}

// DeleteLookupTableWithContext is the context-aware variant of DeleteLookupTable.
func (a *LookupTables) DeleteLookupTableWithContext(ctx context.Context, accountID int, name string) (*LookupTable, error) {
	path, err := a.tablePath(accountID, name)
	if err != nil {
		return nil, err
	}

	var table LookupTable
	if err := a.do(ctx, http.MethodDelete, path, "application/json", nil, &table); err != nil {
		return nil, err
	}

	return &table, nil
}

func (a *LookupTables) upload(ctx context.Context, method string, accountID int, name string, input LookupTableInput) (*LookupTable, error) {
	if input.CSV == "" {
		return nil, fmt.Errorf("lookuptables: the table's CSV is required")
	}
	path, err := a.tablePath(accountID, name)
	if err != nil {
		return nil, err
	}

	build := func() (io.Reader, string, error) {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="table"; filename="table.csv"`)
		header.Set("Content-Type", "text/csv")
		part, err := w.CreatePart(header)
		if err != nil {
			return nil, "", err
		}
		if _, err := io.WriteString(part, input.CSV); err != nil {
			return nil, "", err
		}
		if input.Description != nil {
			if err := w.WriteField("description", *input.Description); err != nil {
				return nil, "", err
			}
		}
		if err := w.Close(); err != nil {
			return nil, "", err
		}
		return &body, w.FormDataContentType(), nil
	}

	var table LookupTable
	if err := a.do(ctx, method, path, "application/json", build, &table); err != nil {
		return nil, err
	}

	return &table, nil
}

// baseURL returns the endpoint of the client's region.
func (a *LookupTables) baseURL() (string, error) {
	region := a.config.Region()
	base := strings.TrimRight(region.NRQLLookupURL(), "/")
	if base == "" {
		return "", fmt.Errorf("lookuptables: %w in the %s region; set NEW_RELIC_NRQL_LOOKUP_BASE_URL to the endpoint to use", ErrNotAvailable, region)
	}

	return base, nil
}

// tablePath returns the URL of one table.
func (a *LookupTables) tablePath(accountID int, name string) (string, error) {
	if accountID < 1 {
		return "", fmt.Errorf("lookuptables: a valid account ID is required")
	}
	if name == "" {
		return "", fmt.Errorf("lookuptables: the table name is required")
	}
	base, err := a.baseURL()
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s/accounts/%d/%s", base, accountID, url.PathEscape(name)), nil
}

// rawBody is a response target that keeps the body undecoded.
type rawBody []byte

type bodyBuilder func() (io.Reader, string, error)

// do sends a request, repeating it when the response says it is worth it. The
// shared client in internal/http reads every response as JSON, which the CSV
// content and the multipart upload are not, so the requests go out directly,
// through the transport and timeout of the configuration.
func (a *LookupTables) do(ctx context.Context, method, target, accept string, build bodyBuilder, out interface{}) error {
	idempotent := method != http.MethodPost
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		retryAfter, err := a.once(ctx, method, target, accept, build, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt == maxAttempts || !a.shouldRetryError(ctx, err, idempotent) {
			return err
		}
		delay := retryAfter
		if delay <= 0 {
			delay = time.Duration(attempt) * 500 * time.Millisecond
		}
		a.logger.Debug(fmt.Sprintf("retrying request (attempt %d)", attempt), "method", method, "url", target, "error", err.Error())
		if err := a.sleep(ctx, delay); err != nil {
			return err
		}
	}

	return lastErr
}

// shouldRetryError reports whether a failed request is worth repeating: a response whose status
// says so, or, for repeatable methods, a network error such as a connection reset. A request that
// ended because its context did is never repeated.
func (a *LookupTables) shouldRetryError(ctx context.Context, err error, idempotent bool) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return shouldRetry(apiErr.StatusCode, idempotent)
	}
	if ctx.Err() != nil || !idempotent {
		return false
	}
	var netErr net.Error
	return errors.As(err, &netErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// shouldRetry reports whether a response is worth repeating. A 429 was not processed, so it is
// safe for every method; a gateway error may have been, so only repeatable methods retry it.
func shouldRetry(status int, idempotent bool) bool {
	switch status {
	case http.StatusTooManyRequests:
		return true
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return idempotent
	}

	return false
}

func (a *LookupTables) once(ctx context.Context, method, target, accept string, build bodyBuilder, out interface{}) (time.Duration, error) {
	if a.config.PersonalAPIKey == "" {
		return 0, fmt.Errorf("lookuptables: a User API key is required (config.PersonalAPIKey)")
	}

	var body io.Reader
	var contentType string
	if build != nil {
		var err error
		body, contentType, err = build()
		if err != nil {
			return 0, fmt.Errorf("lookuptables: building the %s request: %w", method, err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Api-Key", a.config.PersonalAPIKey)
	req.Header.Set("Accept", accept)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if a.config.UserAgent != "" {
		req.Header.Set("User-Agent", a.config.UserAgent)
	}

	a.logger.Debug("performing request", "method", method, "url", target)
	resp, err := a.httpClient().Do(req)
	if err != nil {
		return 0, fmt.Errorf("lookuptables: %s %s: %w", method, target, err)
	}
	defer func() { _ = resp.Body.Close() }()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return 0, fmt.Errorf("lookuptables: reading the response to %s %s: %w", method, target, err)
	}
	a.logger.Trace("request completed", "method", method, "url", target, "status_code", resp.StatusCode)

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return parseRetryAfter(resp.Header.Get("Retry-After")), &APIError{
			Method:     method,
			Path:       req.URL.Path,
			StatusCode: resp.StatusCode,
			Message:    errorMessage(payload, resp.StatusCode),
		}
	}
	switch dst := out.(type) {
	case nil:
	case *rawBody:
		*dst = payload
	default:
		if err := json.Unmarshal(payload, dst); err != nil {
			return 0, fmt.Errorf("lookuptables: decoding the response to %s %s: %w", method, req.URL.Path, err)
		}
	}

	return 0, nil
}

func (a *LookupTables) httpClient() *http.Client {
	c := &http.Client{Timeout: defaultTimeout}
	if a.config.Timeout != nil {
		c.Timeout = *a.config.Timeout
	}
	if a.config.HTTPTransport != nil {
		c.Transport = a.config.HTTPTransport
	}

	return c
}

// errorMessage extracts the message from either error shape the service uses:
// {"code":400,"message":"..."} for validation errors and {"errors":[{"message":"..."}]} for
// authentication and authorization errors.
func errorMessage(payload []byte, status int) string {
	var shaped struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(payload, &shaped); err == nil {
		if shaped.Message != "" {
			return shaped.Message
		}
		var messages []string
		for _, e := range shaped.Errors {
			if e.Message != "" {
				messages = append(messages, e.Message)
			}
		}
		if len(messages) > 0 {
			return strings.Join(messages, "; ")
		}
	}
	if text := strings.TrimSpace(string(payload)); text != "" && len(text) <= 300 {
		return text
	}

	return http.StatusText(status)
}

func parseRetryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds <= 0 {
		return 0
	}
	if seconds > 30 {
		seconds = 30
	}

	return time.Duration(seconds) * time.Second
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
