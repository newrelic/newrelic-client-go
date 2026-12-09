//go:build unit
// +build unit

package alerts

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type capturedRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
}

// newCapturingClient replies to every request with response and records the request it got.
func newCapturingClient(t *testing.T, response string) (Alerts, *capturedRequest) {
	captured := &capturedRequest{}
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(captured))
		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(response))
		require.NoError(t, err)
	}))
	return client, captured
}

func TestUnitStandardsSearch(t *testing.T) {
	t.Parallel()
	client, captured := newCapturingClient(t, `{"data":{"actor":{"account":{"alerts":{"standardsSearch":{
		"totalCount":3,"nextCursor":"next-page",
		"items":[{"id":"21","key":"cpu_usage","entityDomainType":{"domain":"INFRA","type":"HOST"},"name":"CPU usage (%)",
			"conditionTemplates":[{"id":"411","key":"infrastructure_agent","version":2,"name":"CPU usage (%) (Infrastructure Agent)"}]}]}}}}}}`)
	cursor := "prev-page"
	first := 1

	result, err := client.StandardsSearch(1234, AlertsStandardFilterInput{
		Key:              &AlertsStandardKeyInput{In: []string{"cpu_usage"}},
		EntityDomainType: &AlertsStandardEntityDomainTypeInput{In: []DomainTypeInput{{Domain: "INFRA", Type: "HOST"}}},
	}, &cursor, &first)

	require.NoError(t, err)
	assert.Contains(t, captured.Query, "standardsSearch(cursor: $cursor, filter: $filter, first: $first)")
	assert.Equal(t, map[string]interface{}{
		"key": map[string]interface{}{"in": []interface{}{"cpu_usage"}},
		"entityDomainType": map[string]interface{}{"in": []interface{}{
			map[string]interface{}{"domain": "INFRA", "type": "HOST"},
		}},
	}, captured.Variables["filter"])
	assert.Equal(t, "prev-page", captured.Variables["cursor"])
	assert.Equal(t, float64(1), captured.Variables["first"])
	require.NotNil(t, result.NextCursor)
	assert.Equal(t, "next-page", *result.NextCursor)
	assert.Equal(t, 3, result.TotalCount)
	require.Len(t, result.Items, 1)
	standard := result.Items[0]
	assert.Equal(t, "cpu_usage", *standard.Key)
	assert.Equal(t, DomainType{Domain: "INFRA", Type: "HOST"}, standard.EntityDomainType)
	require.Len(t, standard.ConditionTemplates, 1)
	template := standard.ConditionTemplates[0]
	assert.Equal(t, "411", template.ID)
	assert.Equal(t, "infrastructure_agent", *template.Key)
	assert.Equal(t, 2, template.Version)
	assert.Equal(t, "CPU usage (%) (Infrastructure Agent)", template.Name)
}

func TestUnitStandardsSearchLastPage(t *testing.T) {
	t.Parallel()
	client, captured := newCapturingClient(t, `{"data":{"actor":{"account":{"alerts":{"standardsSearch":{
		"totalCount":0,"nextCursor":null,"items":[]}}}}}}`)

	result, err := client.StandardsSearch(1234, AlertsStandardFilterInput{}, nil, nil)

	require.NoError(t, err)
	assert.Nil(t, captured.Variables["cursor"])
	assert.Nil(t, captured.Variables["first"])
	assert.Nil(t, result.NextCursor)
	assert.Empty(t, result.Items)
}

const testConditionCreateJSON = `{"data":{"alertsConditionCreate":{"requestId":"c1f6a2e0-3b7d-4f1a-9a52-6d0e8b4c2f71"}}}`

func TestUnitCreateConditionFromTemplate(t *testing.T) {
	t.Parallel()
	client, captured := newCapturingClient(t, testConditionCreateJSON)
	name := "CPU usage (%)"
	value := "db-01"

	request, err := client.CreateConditionFromTemplate(1234567, "7654321",
		AlertsConditionTemplateReferenceInput{ID: "411", Version: 2},
		AlertsConditionInput{
			Name: &name,
			Terms: &AlertsConditionTermsInput{StaticTerms: []AlertsStaticConditionTermInput{{
				Priority: NrqlConditionPriorities.Critical,
				UserDefinedThresholds: &[]AlertsScopedThresholdInput{{
					Facets:    []AlertsFacetValueInput{{Name: "entityName", Value: &value}},
					Threshold: 98,
				}},
			}}},
		})

	require.NoError(t, err)
	assert.Contains(t, captured.Query, "alertsConditionCreate(accountId: $accountId, policyId: $policyId, template: $template, condition: $condition)")
	assert.Contains(t, captured.Query, "$template: AlertsConditionTemplateReferenceInput!")
	assert.Contains(t, captured.Query, "$condition: AlertsConditionInput!")
	assert.Equal(t, map[string]interface{}{
		"accountId": float64(1234567),
		"policyId":  "7654321",
		"template":  map[string]interface{}{"id": "411", "version": float64(2)},
		"condition": map[string]interface{}{
			"name": "CPU usage (%)",
			"terms": map[string]interface{}{"staticTerms": []interface{}{map[string]interface{}{
				"priority": "CRITICAL",
				"userDefinedThresholds": []interface{}{map[string]interface{}{
					"facets":    []interface{}{map[string]interface{}{"name": "entityName", "value": "db-01"}},
					"threshold": float64(98),
				}},
			}}},
		},
	}, captured.Variables)
	assert.Equal(t, "c1f6a2e0-3b7d-4f1a-9a52-6d0e8b4c2f71", request.RequestID)
}

func TestUnitCreateConditionFromTemplateLeavesOutTerms(t *testing.T) {
	t.Parallel()
	client, captured := newCapturingClient(t, testConditionCreateJSON)

	_, err := client.CreateConditionFromTemplate(1234, "7654321",
		AlertsConditionTemplateReferenceInput{ID: "411", Version: 2}, AlertsConditionInput{})

	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{}, captured.Variables["condition"])
}

func TestUnitGetConditionRequest(t *testing.T) {
	t.Parallel()

	t.Run("succeeded", func(t *testing.T) {
		t.Parallel()
		client, captured := newCapturingClient(t, `{"data":{"actor":{"account":{"alerts":{"conditionRequest":{
			"requestId":"req-1","status":"SUCCEEDED","conditionId":"48213377"}}}}}}`)

		request, err := client.GetConditionRequest(1234, "req-1")

		require.NoError(t, err)
		assert.Contains(t, captured.Query, "conditionRequest(requestId: $requestId)")
		assert.Equal(t, "req-1", captured.Variables["requestId"])
		assert.Equal(t, float64(1234), captured.Variables["accountId"])
		assert.Contains(t, captured.Query, "... on AlertsSucceededConditionRequest { conditionId }")
		assert.Contains(t, captured.Query, "... on AlertsFailedConditionRequest { error { code message } }")
		assert.Equal(t, AlertsConditionRequestStatusTypes.SUCCEEDED, request.Status)
		assert.Equal(t, "48213377", *request.ConditionID)
		assert.Nil(t, request.Error)
	})

	t.Run("failed", func(t *testing.T) {
		t.Parallel()
		client, _ := newCapturingClient(t, `{"data":{"actor":{"account":{"alerts":{"conditionRequest":{
			"requestId":"req-2","status":"FAILED",
			"error":{"code":"TIMED_OUT","message":"condition creation timed out"}}}}}}}`)

		request, err := client.GetConditionRequest(1234, "req-2")

		require.NoError(t, err)
		assert.Equal(t, AlertsConditionRequestStatusTypes.FAILED, request.Status)
		assert.Equal(t, &AlertsConditionRequestError{
			Code:    AlertsConditionRequestErrorCodeTypes.TIMED_OUT,
			Message: "condition creation timed out",
		}, request.Error)
		assert.Nil(t, request.ConditionID)
	})

	t.Run("null", func(t *testing.T) {
		t.Parallel()
		client, _ := newCapturingClient(t, `{"data":{"actor":{"account":{"alerts":{"conditionRequest":null}}}}}`)

		request, err := client.GetConditionRequest(1234, "gone")

		require.NoError(t, err)
		assert.Nil(t, request)
	})
}
