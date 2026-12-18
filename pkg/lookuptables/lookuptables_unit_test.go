//go:build unit
// +build unit

// Unit tests for the lookuptables package. Every network call is served by an
// httptest.Server, so the tests need no credentials.

package lookuptables

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/newrelic/newrelic-client-go/v2/pkg/config"
	nrErrors "github.com/newrelic/newrelic-client-go/v2/pkg/errors"
	"github.com/newrelic/newrelic-client-go/v2/pkg/region"
)

const (
	testKey      = "NRAK-secret"
	testCSV      = "id,region\n1,us-east\n"
	metadataJSON = `{"accountId":42,"name":"regions","description":"d","guid":"g-1","size":12,"rows":1,"updatedBy":"someone@example.com","updatedAt":"2026-12-15T19:18:49Z"}`
)

// newTestClient returns a client whose lookup tables endpoint is a server running handler.
func newTestClient(t *testing.T, handler http.HandlerFunc) LookupTables {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	cfg := config.New()
	cfg.PersonalAPIKey = testKey
	cfg.UserAgent = "test-agent/1.0"
	cfg.LogLevel = "error"
	cfg.Region().SetNRQLLookupBaseURL(server.URL + "/v1/")

	c := New(cfg)
	c.sleep = func(context.Context, time.Duration) error { return nil }

	return c
}

type uploadedForm struct {
	table       string
	tableType   string
	description *string
}

func readUpload(t *testing.T, r *http.Request) uploadedForm {
	t.Helper()

	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	require.NoError(t, err)
	require.Equal(t, "multipart/form-data", mediaType)

	var form uploadedForm
	reader := multipart.NewReader(r.Body, params["boundary"])
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		data, _ := io.ReadAll(part)
		switch part.FormName() {
		case "table":
			form.table = string(data)
			form.tableType = part.Header.Get("Content-Type")
		case "description":
			s := string(data)
			form.description = &s
		default:
			t.Fatalf("unexpected form field %q", part.FormName())
		}
	}

	return form
}

func TestCreateLookupTable_SendsTheCSVAsGivenWithAuth(t *testing.T) {
	t.Parallel()

	// The package does not touch the CSV: BOM, CRLF and quoting go out unchanged.
	const csv = "\ufeffa,b\r\n\"x,y\",2"
	desc := "my table"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/accounts/42/regions", r.URL.Path)
		assert.Equal(t, testKey, r.Header.Get("Api-Key"))
		assert.Equal(t, "test-agent/1.0", r.Header.Get("User-Agent"))
		assert.Equal(t, "application/json", r.Header.Get("Accept"))

		form := readUpload(t, r)
		assert.Equal(t, csv, form.table)
		assert.Equal(t, "text/csv", form.tableType)
		require.NotNil(t, form.description)
		assert.Equal(t, "my table", *form.description)
		_, _ = io.WriteString(w, metadataJSON)
	})

	table, err := c.CreateLookupTable(42, "regions", LookupTableInput{CSV: csv, Description: &desc})
	require.NoError(t, err)
	assert.Equal(t, "g-1", table.GUID)
	assert.Equal(t, 1, table.Rows)
	assert.Equal(t, 12, table.Size)
	assert.Equal(t, 42, table.AccountID)
	require.NotNil(t, table.Description)
	assert.Equal(t, "d", *table.Description)
	assert.True(t, table.UpdatedAt.Equal(time.Date(2026, 12, 15, 19, 18, 49, 0, time.UTC)), table.UpdatedAt)
}

func TestUpdateLookupTable_DescriptionHandling(t *testing.T) {
	t.Parallel()

	empty := ""
	for name, tt := range map[string]struct {
		description *string
		want        *string
	}{
		"omitted when nil": {nil, nil},
		"sent when empty":  {&empty, &empty},
	} {
		tt := tt
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPut, r.Method)
				assert.Equal(t, tt.want, readUpload(t, r).description)
				_, _ = io.WriteString(w, metadataJSON)
			})
			_, err := c.UpdateLookupTable(42, "regions", LookupTableInput{CSV: testCSV, Description: tt.description})
			require.NoError(t, err)
		})
	}
}

func TestGetLookupTable_DistinguishesNullFromEmptyDescription(t *testing.T) {
	t.Parallel()

	empty := ""
	for _, tt := range []struct {
		body string
		want *string
	}{
		{`{"name":"t","description":null}`, nil},
		{`{"name":"t"}`, nil},
		{`{"name":"t","description":""}`, &empty},
	} {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, tt.body) })
		table, err := c.GetLookupTable(1, "t")
		require.NoError(t, err)
		assert.Equal(t, tt.want, table.Description, tt.body)
	}
}

func TestGetLookupTableCSV_ReturnsTheBodyUntouched(t *testing.T) {
	t.Parallel()

	const body = "id,label\n007,\"a,b\"\n"
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "text/csv", r.Header.Get("Accept"))
		w.Header().Set("Content-Type", "text/csv")
		_, _ = io.WriteString(w, body)
	})

	csv, err := c.GetLookupTableCSV(1, "t")
	require.NoError(t, err)
	assert.Equal(t, body, csv)
}

func TestDeleteLookupTable(t *testing.T) {
	t.Parallel()

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/accounts/7/gone" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":404,"message":"HTTP 404 Not Found"}`)
			return
		}
		assert.Equal(t, http.MethodDelete, r.Method)
		_, _ = io.WriteString(w, metadataJSON)
	})

	table, err := c.DeleteLookupTable(7, "here")
	require.NoError(t, err)
	assert.Equal(t, "g-1", table.GUID, "the details of the deleted table are returned")

	_, err = c.DeleteLookupTable(7, "gone")
	require.Error(t, err)
	assert.True(t, IsNotFound(err))
	assert.False(t, IsNotFound(nil))
	assert.False(t, IsAlreadyExists(err))
}

func TestListLookupTables_AcceptsBothShapes(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"wrapped": `{"summaries":[{"name":"a","rows":1},{"name":"b","rows":2}]}`,
		"bare":    `[{"name":"a","rows":1},{"name":"b","rows":2}]`,
	} {
		body := body
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/v1/accounts/5", r.URL.Path)
				_, _ = io.WriteString(w, body)
			})
			tables, err := c.ListLookupTables(5)
			require.NoError(t, err)
			require.Len(t, tables, 2)
			assert.Equal(t, "a", tables[0].Name)
			assert.Equal(t, 2, tables[1].Rows)
		})
	}

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, `{"summaries":[]}`) })
	tables, err := c.ListLookupTables(5)
	require.NoError(t, err)
	assert.Empty(t, tables)
}

func TestErrors(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name       string
		status     int
		body       string
		wantMsg    string
		wantExists bool
	}{
		{"validation shape", 400, `{"code":400,"message":"Lookup tables must contain at least 2 columns."}`, "Lookup tables must contain at least 2 columns.", false},
		{"already exists", 400, `{"code":400,"message":"Table already exists."}`, "Table already exists.", true},
		{"auth shape", 401, `{"errors":[{"message":"authentication required"}]}`, "authentication required", false},
		{"auth shape with several messages", 403, `{"errors":[{"message":"not authorized for account"},{"message":"second"}]}`, "not authorized for account; second", false},
		{"plain text", 502, `upstream unavailable`, "upstream unavailable", false},
		{"empty body", 500, ``, "Internal Server Error", false},
		{"too large", 413, `{"code":413,"message":"Table size exceeds maximum allowed."}`, "Table size exceeds maximum allowed.", false},
	} {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			})

			// Create is not retried on gateway errors, so one request is made.
			_, err := c.CreateLookupTable(1, "t", LookupTableInput{CSV: testCSV})
			var apiErr *APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, tt.status, apiErr.StatusCode)
			assert.Equal(t, tt.wantMsg, apiErr.Message)
			assert.Equal(t, tt.wantExists, IsAlreadyExists(err))
			assert.Equal(t, tt.status == 401, IsUnauthorized(err))
			assert.Equal(t, tt.status == 403, IsForbidden(err))
			assert.NotContains(t, err.Error(), testKey, "the API key must never appear in an error")
		})
	}
}

func TestAPIError_UnwrapsToTheGenericClientErrors(t *testing.T) {
	t.Parallel()

	notFound := &APIError{StatusCode: http.StatusNotFound, Message: "gone"}
	var nf *nrErrors.NotFound
	assert.True(t, errors.As(notFound, &nf))

	unauthorized := &APIError{StatusCode: http.StatusUnauthorized, Message: "no"}
	var ua *nrErrors.UnauthorizedError
	assert.True(t, errors.As(unauthorized, &ua))

	assert.NoError(t, errors.Unwrap(&APIError{StatusCode: http.StatusBadRequest}))
}

func TestRetries(t *testing.T) {
	t.Parallel()

	run := func(t *testing.T, status int, okAfter int32, call func(c LookupTables) error) (int32, error) {
		var calls atomic.Int32
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) > okAfter {
				_, _ = io.WriteString(w, metadataJSON)
				return
			}
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(status)
		})
		err := call(c)

		return calls.Load(), err
	}
	create := func(c LookupTables) error {
		_, err := c.CreateLookupTable(1, "t", LookupTableInput{CSV: testCSV})
		return err
	}
	update := func(c LookupTables) error {
		_, err := c.UpdateLookupTable(1, "t", LookupTableInput{CSV: testCSV})
		return err
	}
	read := func(c LookupTables) error { _, err := c.GetLookupTable(1, "t"); return err }

	t.Run("429 is retried for every method", func(t *testing.T) {
		for name, call := range map[string]func(LookupTables) error{"create": create, "update": update, "read": read} {
			calls, err := run(t, 429, 2, call)
			assert.NoError(t, err, name)
			assert.EqualValues(t, 3, calls, name)
		}
	})
	t.Run("503 is retried for repeatable methods", func(t *testing.T) {
		for name, call := range map[string]func(LookupTables) error{"update": update, "read": read} {
			calls, err := run(t, 503, 1, call)
			assert.NoError(t, err, name)
			assert.EqualValues(t, 2, calls, name)
		}
	})
	t.Run("503 is not retried for create", func(t *testing.T) {
		calls, err := run(t, 503, 1, create)
		assert.Error(t, err)
		assert.EqualValues(t, 1, calls)
	})
	t.Run("gives up after three attempts", func(t *testing.T) {
		calls, err := run(t, 503, 99, read)
		assert.Error(t, err)
		assert.EqualValues(t, 3, calls)
	})
	t.Run("client errors are not retried", func(t *testing.T) {
		calls, err := run(t, 400, 99, read)
		assert.Error(t, err)
		assert.EqualValues(t, 1, calls)
	})
	t.Run("a canceled context stops the wait", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) })
		ctx, cancel := context.WithCancel(context.Background())
		c.sleep = func(ctx context.Context, d time.Duration) error { cancel(); return ctx.Err() }
		_, err := c.GetLookupTableWithContext(ctx, 1, "t")
		assert.ErrorIs(t, err, context.Canceled)
	})
}

func TestRetries_NetworkErrors(t *testing.T) {
	t.Parallel()

	// resetFirst drops the connection of the first request without answering, as a load balancer
	// does when it recycles a connection.
	resetFirst := func(calls *atomic.Int32) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				conn, _, err := w.(http.Hijacker).Hijack()
				require.NoError(t, err)
				_ = conn.Close()
				return
			}
			_, _ = io.WriteString(w, metadataJSON)
		}
	}

	t.Run("a repeatable method is retried", func(t *testing.T) {
		var calls atomic.Int32
		c := newTestClient(t, resetFirst(&calls))
		_, err := c.GetLookupTable(1, "t")
		require.NoError(t, err)
		assert.EqualValues(t, 2, calls.Load())

		calls.Store(0)
		_, err = c.UpdateLookupTable(1, "t", LookupTableInput{CSV: testCSV})
		require.NoError(t, err)
		assert.EqualValues(t, 2, calls.Load())
	})
	t.Run("create is not retried, because it may have been processed", func(t *testing.T) {
		var calls atomic.Int32
		c := newTestClient(t, resetFirst(&calls))
		_, err := c.CreateLookupTable(1, "t", LookupTableInput{CSV: testCSV})
		require.Error(t, err)
		assert.EqualValues(t, 1, calls.Load())
	})
	t.Run("gives up after three attempts", func(t *testing.T) {
		var calls atomic.Int32
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		})
		_, err := c.GetLookupTable(1, "t")
		require.Error(t, err)
		assert.EqualValues(t, 3, calls.Load())
	})
	t.Run("a finished context is not retried", func(t *testing.T) {
		var calls atomic.Int32
		c := newTestClient(t, resetFirst(&calls))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := c.GetLookupTableWithContext(ctx, 1, "t")
		require.ErrorIs(t, err, context.Canceled)
		assert.EqualValues(t, 0, calls.Load())
	})
}

func TestTablePath_EscapesTheName(t *testing.T) {
	t.Parallel()

	var path string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		_, _ = io.WriteString(w, metadataJSON)
	})
	_, err := c.GetLookupTable(9, "a/b c?d")
	require.NoError(t, err)
	assert.Equal(t, "/v1/accounts/9/a%2Fb%20c%3Fd", path)
}

func TestValidation(t *testing.T) {
	t.Parallel()

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no request should be made, got %s %s", r.Method, r.URL.Path)
	})

	_, err := c.GetLookupTable(0, "t")
	assert.ErrorContains(t, err, "account ID")
	_, err = c.GetLookupTable(1, "")
	assert.ErrorContains(t, err, "name")
	_, err = c.CreateLookupTable(1, "t", LookupTableInput{})
	assert.ErrorContains(t, err, "CSV")
	_, err = c.ListLookupTables(0)
	assert.ErrorContains(t, err, "account ID")

	noKey := New(config.New())
	_, err = noKey.GetLookupTable(1, "t")
	assert.ErrorContains(t, err, "API key")
}

func TestRegionWithoutAnEndpoint(t *testing.T) {
	t.Parallel()

	cfg := config.New()
	cfg.PersonalAPIKey = testKey
	gov, err := region.Get(region.GOV)
	require.NoError(t, err)
	require.NoError(t, cfg.SetRegion(gov))

	c := New(cfg)
	_, err = c.GetLookupTable(1, "t")
	require.ErrorIs(t, err, ErrNotAvailable)
	assert.ErrorContains(t, err, "GOV")
	assert.ErrorContains(t, err, "NEW_RELIC_NRQL_LOOKUP_BASE_URL")

	_, err = c.ListLookupTables(1)
	assert.ErrorIs(t, err, ErrNotAvailable)
}

func TestEndpointOverrideFromTheEnvironment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/custom/v1/accounts/1/t", r.URL.Path)
		_, _ = io.WriteString(w, metadataJSON)
	}))
	t.Cleanup(server.Close)
	t.Setenv("NEW_RELIC_NRQL_LOOKUP_BASE_URL", server.URL+"/custom/v1")

	// A region without an endpoint of its own works once the endpoint is given.
	gov, err := region.Get(region.GOV)
	require.NoError(t, err)
	cfg := config.New()
	cfg.PersonalAPIKey = testKey
	require.NoError(t, cfg.SetRegion(gov))

	c := New(cfg)
	_, err = c.GetLookupTable(1, "t")
	require.NoError(t, err)
}

func TestTheServiceEndpointOfEveryRegion(t *testing.T) {
	t.Parallel()

	for name, want := range map[region.Name]string{
		region.US:      "https://nrql-lookup.service.newrelic.com/v1/accounts/1",
		region.EU:      "https://nrql-lookup.service.eu.newrelic.com/v1/accounts/1",
		region.JP:      "https://nrql-lookup.service.jp.newrelic.com/v1/accounts/1",
		region.Staging: "https://nrql-lookup.staging-service.newrelic.com/v1/accounts/1",
		region.GOV:     "",
	} {
		assert.Equal(t, want, strings.TrimSuffix(region.Regions[name].NRQLLookupURL("accounts", "1"), "/"), name)
	}
}
