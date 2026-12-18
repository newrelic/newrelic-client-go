//go:build integration
// +build integration

// These integration tests exercise the lookup tables lifecycle against a real
// New Relic account.
//
// Required environment variables:
//   NEW_RELIC_API_KEY    - User API key
//   NEW_RELIC_ACCOUNT_ID - account the tables are stored in
//   NEW_RELIC_REGION     - optional, US by default

package lookuptables

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mock "github.com/newrelic/newrelic-client-go/v2/pkg/testhelpers"
)

func newIntegrationTestClient(t *testing.T) LookupTables {
	return New(mock.NewIntegrationTestConfig(t))
}

// testAccountID returns the account the integration tests store their tables in.
func testAccountID(t *testing.T) int {
	id, err := strconv.Atoi(os.Getenv("NEW_RELIC_ACCOUNT_ID"))
	if err != nil {
		t.Skip("integration tests for lookup tables need NEW_RELIC_ACCOUNT_ID")
	}

	return id
}

// newTestTable reserves a table name that is removed when the test ends.
func newTestTable(t *testing.T, c LookupTables, accountID int) string {
	name := fmt.Sprintf("client_go_test_%d_%d", time.Now().Unix(), rand.Intn(1_000_000))
	t.Cleanup(func() { _, _ = c.DeleteLookupTable(accountID, name) })

	return name
}

func TestIntegrationLookupTables_Lifecycle(t *testing.T) {
	t.Parallel()

	c := newIntegrationTestClient(t)
	accountID := testAccountID(t)
	name := newTestTable(t, c, accountID)
	description := "created by newrelic-client-go"

	created, err := c.CreateLookupTable(accountID, name, LookupTableInput{
		CSV:         "id,region\n1,us-east\n2,\"us,west\"\n",
		Description: &description,
	})
	require.NoError(t, err)
	assert.Equal(t, name, created.Name)
	assert.Equal(t, accountID, created.AccountID)
	assert.Equal(t, 2, created.Rows)
	assert.NotEmpty(t, created.GUID)
	require.NotNil(t, created.Description)
	assert.Equal(t, description, *created.Description)

	// Metadata and content come from two calls.
	got, err := c.GetLookupTable(accountID, name)
	require.NoError(t, err)
	assert.Equal(t, created.GUID, got.GUID)

	csv, err := c.GetLookupTableCSV(accountID, name)
	require.NoError(t, err)
	assert.Equal(t, "id,region\n1,us-east\n2,\"us,west\"\n", normalizeNewlines(csv), "the cell text comes back as uploaded")

	tables, err := c.ListLookupTables(accountID)
	require.NoError(t, err)
	var listed bool
	for _, table := range tables {
		listed = listed || table.Name == name
	}
	assert.True(t, listed, "the table appears in the account's list")

	// A second create with the same name is refused.
	_, err = c.CreateLookupTable(accountID, name, LookupTableInput{CSV: "id,region\n1,x\n"})
	require.Error(t, err)
	assert.True(t, IsAlreadyExists(err), err)

	// An update replaces the table as a whole: new content, new GUID, and no description.
	updated, err := c.UpdateLookupTable(accountID, name, LookupTableInput{CSV: "id,region\n1,eu-west\n"})
	require.NoError(t, err)
	assert.Equal(t, 1, updated.Rows)
	assert.NotEqual(t, created.GUID, updated.GUID)
	assert.Nil(t, updated.Description)

	csv, err = c.GetLookupTableCSV(accountID, name)
	require.NoError(t, err)
	assert.Equal(t, "id,region\n1,eu-west\n", normalizeNewlines(csv))

	deleted, err := c.DeleteLookupTable(accountID, name)
	require.NoError(t, err)
	assert.Equal(t, updated.GUID, deleted.GUID)

	_, err = c.GetLookupTable(accountID, name)
	assert.True(t, IsNotFound(err), err)
	_, err = c.DeleteLookupTable(accountID, name)
	assert.True(t, IsNotFound(err), err)
}

func TestIntegrationLookupTables_RejectsAnInvalidTable(t *testing.T) {
	t.Parallel()

	c := newIntegrationTestClient(t)
	accountID := testAccountID(t)
	name := newTestTable(t, c, accountID)

	// The service needs at least two columns.
	_, err := c.CreateLookupTable(accountID, name, LookupTableInput{CSV: "only\n1\n"})
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 400, apiErr.StatusCode)
	assert.Contains(t, apiErr.Message, "2 columns")
}

func TestIntegrationLookupTables_AnInvalidKeyIsRefused(t *testing.T) {
	t.Parallel()

	cfg := mock.NewIntegrationTestConfig(t)
	cfg.PersonalAPIKey = "NRAK-NOT-A-REAL-KEY"
	c := New(cfg)

	_, err := c.GetLookupTable(testAccountID(t), "anything")
	require.Error(t, err)
	assert.True(t, IsUnauthorized(err) || IsForbidden(err), err)
}

// normalizeNewlines hides the service's choice of line ending.
func normalizeNewlines(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' {
			continue
		}
		out = append(out, s[i])
	}

	return string(out)
}
