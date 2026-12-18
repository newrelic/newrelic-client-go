# lookuptables

The `lookuptables` package manages NRQL lookup tables from Go: CSV tables that New Relic stores and that NRQL queries can join against.

The lookup tables service is a REST API of its own, separate from NerdGraph. It takes the User API key as `Api-Key`; the endpoint of each region is in `pkg/region/region_constants.go`.

| Operation | Method | Request |
|---|---|---|
| Create a table | `CreateLookupTable` | `POST /v1/accounts/{account}/{name}`, multipart |
| Read a table's details | `GetLookupTable` | `GET /v1/accounts/{account}/{name}` |
| Read a table's content | `GetLookupTableCSV` | `GET /v1/accounts/{account}/{name}`, `Accept: text/csv` |
| Replace a table | `UpdateLookupTable` | `PUT /v1/accounts/{account}/{name}`, multipart |
| List an account's tables | `ListLookupTables` | `GET /v1/accounts/{account}` |
| Delete a table | `DeleteLookupTable` | `DELETE /v1/accounts/{account}/{name}` |

Every method has a `WithContext` variant.

## Behavior to know about

- **Whole-table writes.** An update replaces the table as a whole. A nil `Description` clears the stored description, and the table's GUID changes.
- **Two reads for one table.** The CSV a table is read back as carries no details, so `GetLookupTable` and `GetLookupTableCSV` are separate calls.
- **Same table, not same bytes.** The service reads the CSV with its own parser and writes it back in its own formatting (line endings, quoting). The cell text is unchanged. Compare tables by their records, not their text.
- **No endpoint in GOV.** `ErrNotAvailable` is returned in a region without an endpoint. `NEW_RELIC_NRQL_LOOKUP_BASE_URL` points the client at one.
- **Retries.** A `429` is retried for every method. A `502`, `503`, `504` or a network error such as a connection reset is retried for every method except create, because the table may already have been created. A request whose context is done is not retried.

## Limits the service enforces

| | |
|---|---|
| Table name | `^[A-Za-z][A-Za-z0-9_:]{0,254}$` |
| Description | under 256 UTF-16 code units |
| Columns | at least 2 |
| Rows | at least 1 data row, at most 20,000 |
| Table size | at most 4,000,000 bytes |
| Cell value | at most 255 UTF-8 bytes |
| Header name | non-blank, at most 255 UTF-16 code units, and not `timestamp` or `eventType` |

A request that breaks a limit gets a `400` (or a `413` for size) whose message says which; it comes back as an `*APIError`.

## Usage

```go
import (
    "fmt"

    "github.com/newrelic/newrelic-client-go/v2/newrelic"
    "github.com/newrelic/newrelic-client-go/v2/pkg/lookuptables"
)

client, err := newrelic.New(
    newrelic.ConfigPersonalAPIKey("YOUR_API_KEY"),
    newrelic.ConfigRegion("US"),
)
if err != nil {
    // handle
}

description := "Where each region is hosted"
table, err := client.LookupTables.CreateLookupTable(12345, "regions", lookuptables.LookupTableInput{
    CSV:         "id,region\n1,us-east\n2,us-west\n",
    Description: &description,
})
if err != nil {
    if lookuptables.IsAlreadyExists(err) {
        // the name is taken
    }
    // handle
}
fmt.Println(table.GUID, table.Rows)

csv, err := client.LookupTables.GetLookupTableCSV(12345, "regions")
```

NRQL reads a table with [`lookup()`](https://docs.newrelic.com/docs/nrql/using-nrql/lookups/); see the [lookup tables documentation](https://docs.newrelic.com/docs/logs/ui-data/lookup-tables-ui/).
