package lookuptables

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	nrErrors "github.com/newrelic/newrelic-client-go/v2/pkg/errors"
)

// ErrNotAvailable is returned, wrapped, when the lookup tables service has no
// endpoint in the client's region.
var ErrNotAvailable = errors.New("the lookup tables service is not available")

// LookupTable describes a stored table. It carries no content; GetLookupTableCSV
// returns that.
type LookupTable struct {
	AccountID int    `json:"accountId"`
	Name      string `json:"name"`
	// Description is nil when the table has none. A table created with an empty
	// description reports "", which is different from nil.
	Description *string `json:"description"`
	GUID        string  `json:"guid"`
	// Size is the size of the stored table in bytes.
	Size int `json:"size"`
	// Rows is the number of data rows, not counting the header.
	Rows int `json:"rows"`
	// UpdatedAt is when the table was last created or replaced.
	UpdatedAt time.Time `json:"updatedAt"`
}

// LookupTableInput is what a table is created or replaced from.
type LookupTableInput struct {
	// CSV is the table: a header row, then at least one data row, with at least
	// two columns.
	CSV string
	// Description is optional, at most 255 UTF-16 code units. Nil sends none,
	// which on a replacement clears the stored one.
	Description *string
}

// APIError is an error response from the lookup tables service.
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("lookup tables API: %s %s returned %d: %s", e.Method, e.Path, e.StatusCode, e.Message)
}

// Unwrap lets errors.As find the generic client errors for the statuses that have one.
func (e *APIError) Unwrap() error {
	switch e.StatusCode {
	case http.StatusNotFound:
		return nrErrors.NewNotFound(e.Message)
	case http.StatusUnauthorized:
		return nrErrors.NewUnauthorizedError()
	}
	return nil
}

// IsNotFound reports whether err says the table, or its account, does not exist.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// IsAlreadyExists reports whether err says a table with that name already exists.
func IsAlreadyExists(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest &&
		strings.Contains(strings.ToLower(apiErr.Message), "already exists")
}

// IsUnauthorized reports whether err says the API key was not accepted.
func IsUnauthorized(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized
}

// IsForbidden reports whether err says the API key may not use the account.
func IsForbidden(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusForbidden
}
