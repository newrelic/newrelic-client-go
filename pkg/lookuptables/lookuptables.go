// Package lookuptables manages NRQL lookup tables: CSV tables stored by New
// Relic that NRQL queries can join against.
//
// The lookup tables service is a REST API of its own, separate from NerdGraph.
// It lives at nrql-lookup.service.newrelic.com/v1 (regional variants are in
// pkg/region/region_constants.go) and takes the User API key as `Api-Key`.
// The service stores whole tables: a table is created from a CSV document and
// replaced, not patched, by an update.
//
// This package sends the CSV exactly as given; it neither parses nor
// normalizes it. The service reads it with its own parser and returns the
// table in its own formatting, so the CSV read back is the same table but not
// necessarily the same bytes. Callers that compare tables should compare their
// records, not their text.
//
// For the public documentation on lookup tables, see:
// https://docs.newrelic.com/docs/logs/ui-data/lookup-tables-ui/
package lookuptables

import (
	"time"

	"github.com/newrelic/newrelic-client-go/v2/pkg/config"
	"github.com/newrelic/newrelic-client-go/v2/pkg/logging"
)

// defaultTimeout covers the largest table the service accepts (4,000,000 bytes).
const defaultTimeout = 2 * time.Minute

// LookupTables is the client for the New Relic NRQL lookup tables API.
type LookupTables struct {
	config config.Config
	logger logging.Logger
	// sleep is replaced in tests so retries do not wait.
	sleep sleepFunc
}

// New returns a new LookupTables client. It uses the same authentication and
// transport configuration as every other package in newrelic-client-go: the
// User API key on `config.PersonalAPIKey` is sent as `Api-Key`, and the
// requests go through `config.HTTPTransport` when one is set.
func New(cfg config.Config) LookupTables {
	return LookupTables{
		config: cfg,
		logger: cfg.GetLogger(),
		sleep:  sleepContext,
	}
}
