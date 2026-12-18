//go:build unit
// +build unit

package aimonitoring

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mock "github.com/newrelic/newrelic-client-go/v2/pkg/testhelpers"
)

var (
	testDatasetID = "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVHwwMWExZTU3OS0xZDhhLTdkNTktYmM2OC0wMjhiOTQ0YzMwNDY"
	testVersionID = "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVF9WRVJTSU9OfDAxYTFlNTc5LTFlMmUtN2ZkMi1hYzQ0LTE0NmI2Y2Y0Mzc1YQ"

	testDatasetSearchResponseJSON = `{
		"data": {
			"actor": {
				"entityManagement": {
					"entitySearch": {
						"entities": [
							{
								"__typename": "EntityManagementAimDatasetEntity",
								"id": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVHwwMWExZTU3OS0xZDhhLTdkNTktYmM2OC0wMjhiOTQ0YzMwNDY",
								"name": "PII redaction test",
								"type": "AIM_DATASET",
								"description": "redaction fixtures",
								"latestVersion": 2,
								"latestVersionId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVF9WRVJTSU9OfDAxYTFlNTc5LTFlMmUtN2ZkMi1hYzQ0LTE0NmI2Y2Y0Mzc1YQ",
								"mode": "TEXT",
								"variables": ["input"],
								"versionCount": 2,
								"tags": [{"key": "team", "values": ["aim"]}],
								"metadata": {"createdAt": 1794851282478, "updatedAt": 1794851282675, "version": 1}
							}
						],
						"nextCursor": "next-page-cursor"
					}
				}
			}
		}
	}`

	testVersionSearchResponseJSON = `{
		"data": {
			"actor": {
				"entityManagement": {
					"entitySearch": {
						"entities": [
							{
								"__typename": "EntityManagementAimDatasetVersionEntity",
								"id": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVF9WRVJTSU9OfDAxYTFlNTc5LTFlMmUtN2ZkMi1hYzQ0LTE0NmI2Y2Y0Mzc1YQ",
								"name": "v1",
								"type": "AIM_DATASET_VERSION",
								"aimDataset": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVHwwMWExZTU3OS0xZDhhLTdkNTktYmM2OC0wMjhiOTQ0YzMwNDY",
								"version": 1,
								"message": "Initial version",
								"recordCount": 9000,
								"metadata": {"createdAt": 1794851282478, "updatedAt": 1794851282675, "version": 1}
							}
						],
						"nextCursor": null
					}
				}
			}
		}
	}`

	testProviderConfigID = "MTE4NTkwOTh8TkdFUHxBSV9QUk9WSURFUl9DT05GSUd8MDFhMjc3ZTgtYTQxOC03ZjQ5LWJjMTgtMDhlMzRiN2E1OTgz"

	testProviderConfigSearchResponseJSON = `{
		"data": {
			"actor": {
				"entityManagement": {
					"entitySearch": {
						"entities": [
							{
								"__typename": "EntityManagementAiProviderConfigEntity",
								"id": "MTE4NTkwOTh8TkdFUHxBSV9QUk9WSURFUl9DT05GSUd8MDFhMjc3ZTgtYTQxOC03ZjQ5LWJjMTgtMDhlMzRiN2E1OTgz",
								"name": "Bedrock judge",
								"type": "AI_PROVIDER_CONFIG",
								"description": "judge model for evals",
								"enabled": true,
								"scope": {"id": "11859098", "type": "ACCOUNT"},
								"additionalParams": [{"key": "region", "value": "us-east-1"}],
								"tags": [{"key": "team", "values": ["aim"]}],
								"metadata": {"createdAt": 1794851282478, "updatedAt": 1794851282675, "version": 1}
							},
							{"__typename": "EntityManagementAiProviderConfigEntity", "id": "disabled-id", "name": "disabled", "enabled": false},
							{"__typename": "EntityManagementAiProviderConfigEntity", "id": "never-toggled-id", "name": "never toggled", "enabled": null}
						],
						"nextCursor": null
					}
				}
			}
		}
	}`

	testDatasetDeleteResponseJSON = `{
		"data": {
			"aimDatasetDelete": {
				"datasetId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVHwwMWExZTU3OS0xZDhhLTdkNTktYmM2OC0wMjhiOTQ0YzMwNDY"
			}
		}
	}`

	testDatasetDeleteVersionResponseJSON = `{
		"data": {
			"aimDatasetDeleteVersion": {
				"versionId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVF9WRVJTSU9OfDAxYTFlNTc5LTFlMmUtN2ZkMi1hYzQ0LTE0NmI2Y2Y0Mzc1YQ"
			}
		}
	}`
)

type graphQLRequestBody struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
}

// newMockResponseCapturingRequest returns a client backed by a mock server that
// serves mockJSONResponse and records the body of the last request it received.
func newMockResponseCapturingRequest(t *testing.T, mockJSONResponse string, statusCode int) (Aimonitoring, *graphQLRequestBody) {
	var lastRequest graphQLRequestBody

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &lastRequest))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)

		_, err = w.Write([]byte(mockJSONResponse))
		require.NoError(t, err)
	}))
	t.Cleanup(ts.Close)

	return New(mock.NewTestConfig(t, ts)), &lastRequest
}

func TestUnitGetEntitySearch_Datasets(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testDatasetSearchResponseJSON, http.StatusOK)

	result, err := client.GetEntitySearch(nil, "type = 'AIM_DATASET'")
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, "type = 'AIM_DATASET'", lastRequest.Variables["query"])
	assert.Nil(t, lastRequest.Variables["cursor"])

	assert.Equal(t, "next-page-cursor", result.NextCursor)
	require.Len(t, result.Entities, 1)

	dataset, ok := result.Entities[0].(*EntityManagementAimDatasetEntity)
	require.True(t, ok, "expected *EntityManagementAimDatasetEntity, got %T", result.Entities[0])
	assert.Equal(t, testDatasetID, dataset.ID)
	assert.Equal(t, "PII redaction test", dataset.Name)
	assert.Equal(t, "redaction fixtures", dataset.Description)
	assert.Equal(t, 2, dataset.LatestVersion)
	assert.Equal(t, testVersionID, dataset.LatestVersionId)
	assert.Equal(t, EntityManagementAimDatasetModeTypes.TEXT, dataset.Mode)
	assert.Equal(t, []string{"input"}, dataset.Variables)
	assert.Equal(t, []EntityManagementTag{{Key: "team", Values: []string{"aim"}}}, dataset.Tags)
}

func TestUnitGetEntitySearch_DatasetVersions(t *testing.T) {
	t.Parallel()

	client, _ := newMockResponseCapturingRequest(t, testVersionSearchResponseJSON, http.StatusOK)

	result, err := client.GetEntitySearch(nil, "type = 'AIM_DATASET_VERSION'")
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Empty(t, result.NextCursor)
	require.Len(t, result.Entities, 1)

	version, ok := result.Entities[0].(*EntityManagementAimDatasetVersionEntity)
	require.True(t, ok, "expected *EntityManagementAimDatasetVersionEntity, got %T", result.Entities[0])
	assert.Equal(t, testVersionID, version.ID)
	assert.Equal(t, "v1", version.Name)
	assert.Equal(t, testDatasetID, version.AimDataset)
	assert.Equal(t, 1, version.Version)
	assert.Equal(t, "Initial version", version.Message)
	assert.Equal(t, 9000, version.RecordCount)
}

func TestUnitGetEntitySearch_AiProviderConfigs(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testProviderConfigSearchResponseJSON, http.StatusOK)

	result, err := client.GetEntitySearch(nil, "type = 'AI_PROVIDER_CONFIG'")
	require.NoError(t, err)
	require.NotNil(t, result)

	for _, field := range []string{"providerType", "url", "apiKey", "apiKeyMasked", "allowlistedModels"} {
		assert.NotContains(t, lastRequest.Query, field)
	}

	require.Len(t, result.Entities, 3)
	providers := make([]*EntityManagementAiProviderConfigEntity, 0, len(result.Entities))
	for _, e := range result.Entities {
		provider, ok := e.(*EntityManagementAiProviderConfigEntity)
		require.True(t, ok, "expected *EntityManagementAiProviderConfigEntity, got %T", e)
		providers = append(providers, provider)
	}

	assert.Equal(t, testProviderConfigID, providers[0].ID)
	assert.Equal(t, "Bedrock judge", providers[0].Name)
	assert.Equal(t, "judge model for evals", providers[0].Description)
	assert.Equal(t, EntityManagementScopedReference{ID: "11859098", Type: EntityManagementEntityScopeTypes.ACCOUNT}, providers[0].Scope)
	assert.Equal(t, []EntityManagementAdditionalParameter{{Key: "region", Value: "us-east-1"}}, providers[0].AdditionalParams)
	assert.Equal(t, []EntityManagementTag{{Key: "team", Values: []string{"aim"}}}, providers[0].Tags)

	require.NotNil(t, providers[0].Enabled)
	assert.True(t, *providers[0].Enabled)
	require.NotNil(t, providers[1].Enabled)
	assert.False(t, *providers[1].Enabled)
	assert.Nil(t, providers[2].Enabled)
}

func TestUnitGetEntitySearch_SendsCursorVariable(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testDatasetSearchResponseJSON, http.StatusOK)

	cursor := "current-page-cursor"
	_, err := client.GetEntitySearch(&cursor, "type = 'AIM_DATASET'")
	require.NoError(t, err)

	assert.Contains(t, lastRequest.Query, "$cursor: String")
	assert.Contains(t, lastRequest.Query, "cursor: $cursor")
	assert.Equal(t, cursor, lastRequest.Variables["cursor"])
}

func TestUnitAimDatasetDelete(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testDatasetDeleteResponseJSON, http.StatusOK)

	result, err := client.AimDatasetDelete(AimDatasetDeleteInput{DatasetId: testDatasetID})
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, map[string]interface{}{"datasetId": testDatasetID}, lastRequest.Variables["dataset"])
	assert.Equal(t, testDatasetID, result.DatasetId)
}

func TestUnitAimDatasetDeleteVersion(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testDatasetDeleteVersionResponseJSON, http.StatusOK)

	result, err := client.AimDatasetDeleteVersion(AimDatasetDeleteVersionInput{
		DatasetId: testDatasetID,
		VersionId: testVersionID,
	})
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, map[string]interface{}{"datasetId": testDatasetID, "versionId": testVersionID}, lastRequest.Variables["version"])
	assert.Equal(t, testVersionID, result.VersionId)
}

var (
	testCreateResponseJSON = `{
		"data": {
			"aimDatasetCreate": {
				"datasetId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVHwwMWExZTU3OS0xZDhhLTdkNTktYmM2OC0wMjhiOTQ0YzMwNDY",
				"versionId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVF9WRVJTSU9OfDAxYTFlNTc5LTFlMmUtN2ZkMi1hYzQ0LTE0NmI2Y2Y0Mzc1YQ"
			}
		}
	}`

	testCreateFromCsvResponseJSON = `{
		"data": {
			"aimDatasetCreateFromCsv": {
				"datasetId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVHwwMWExZTU3OS0xZDhhLTdkNTktYmM2OC0wMjhiOTQ0YzMwNDY",
				"versionId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVF9WRVJTSU9OfDAxYTFlNTc5LTFlMmUtN2ZkMi1hYzQ0LTE0NmI2Y2Y0Mzc1YQ"
			}
		}
	}`

	testUpdateResponseJSON = `{
		"data": {
			"aimDatasetUpdate": {
				"datasetId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVHwwMWExZTU3OS0xZDhhLTdkNTktYmM2OC0wMjhiOTQ0YzMwNDY"
			}
		}
	}`

	testUpsertRecordsResponseJSON = `{
		"data": {
			"aimDatasetUpsertRecords": {
				"datasetId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVHwwMWExZTU3OS0xZDhhLTdkNTktYmM2OC0wMjhiOTQ0YzMwNDY",
				"versionId": "MTE4NTkwOTh8TkdFUHxBSU1fREFUQVNFVF9WRVJTSU9OfDAxYTFlNTc5LTFlMmUtN2ZkMi1hYzQ0LTE0NmI2Y2Y0Mzc1YQ"
			}
		}
	}`

	testRecordsResponseJSON = `{
		"data": {
			"actor": {
				"account": {
					"aimDataset": {
						"records": {
							"records": [
								{"id": 1, "input": {"prompt": "hello"}, "expected": "hi", "context": "greeting", "additionalFields": {"lang": "en"}},
								{"id": 2, "input": [{"role": "user", "content": "hello"}]}
							],
							"nextCursor": "next-page-cursor",
							"totalCount": 9000
						}
					}
				}
			}
		}
	}`
)

func TestUnitAimDatasetCreate(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testCreateResponseJSON, http.StatusOK)

	result, err := client.AimDatasetCreate(AimDatasetCreateInput{
		Name:  "PII redaction test",
		Mode:  AimDatasetModeTypes.TEXT,
		Scope: AimDatasetScopeInput{ID: "11859098", Type: AimDatasetScopeTypeTypes.ACCOUNT},
		Records: []AimDatasetRecordInput{
			{Input: map[string]interface{}{"prompt": "hello"}, Expected: "hi"},
		},
		Tags: []AimDatasetTagInput{{Key: "team", Values: []string{"aim"}}},
	})
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, map[string]interface{}{
		"name":  "PII redaction test",
		"mode":  "TEXT",
		"scope": map[string]interface{}{"id": "11859098", "type": "ACCOUNT"},
		"records": []interface{}{
			map[string]interface{}{"input": map[string]interface{}{"prompt": "hello"}, "expected": "hi"},
		},
		"tags": []interface{}{
			map[string]interface{}{"key": "team", "values": []interface{}{"aim"}},
		},
	}, lastRequest.Variables["dataset"])
	assert.Equal(t, testDatasetID, result.DatasetId)
	assert.Equal(t, testVersionID, result.VersionId)
}

func TestUnitAimDatasetCreateFromCsv(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testCreateFromCsvResponseJSON, http.StatusOK)

	result, err := client.AimDatasetCreateFromCsv(AimDatasetCreateFromCsvInput{
		Name:  "PII redaction test",
		Csv:   "prompt,answer\nhello,hi\n",
		Scope: AimDatasetScopeInput{ID: "11859098", Type: AimDatasetScopeTypeTypes.ACCOUNT},
		Mapping: AimDatasetCsvMappingInput{
			Mode:        AimDatasetCsvModeTypes.TEXT,
			InputKeys:   []string{"prompt"},
			ExpectedKey: "answer",
		},
	})
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, map[string]interface{}{
		"name":  "PII redaction test",
		"csv":   "prompt,answer\nhello,hi\n",
		"scope": map[string]interface{}{"id": "11859098", "type": "ACCOUNT"},
		"mapping": map[string]interface{}{
			"mode":                "TEXT",
			"inputKeys":           []interface{}{"prompt"},
			"expectedKey":         "answer",
			"additionalFieldKeys": nil,
		},
	}, lastRequest.Variables["dataset"])
	assert.Equal(t, testDatasetID, result.DatasetId)
	assert.Equal(t, testVersionID, result.VersionId)
}

func TestUnitAimDatasetUpdate(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testUpdateResponseJSON, http.StatusOK)

	result, err := client.AimDatasetUpdate(AimDatasetUpdateInput{
		DatasetId:   testDatasetID,
		Description: "updated description",
	})
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, map[string]interface{}{
		"datasetId":   testDatasetID,
		"description": "updated description",
	}, lastRequest.Variables["dataset"])
	assert.Equal(t, testDatasetID, result.DatasetId)
}

func TestUnitAimDatasetUpsertRecords_ReplaceOmitsInsert(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testUpsertRecordsResponseJSON, http.StatusOK)

	result, err := client.AimDatasetUpsertRecords(AimDatasetUpsertRecordsInput{
		DatasetId: testDatasetID,
		Records:   []AimDatasetRecordInput{{Input: "hello"}},
		Message:   "replace all records",
	})
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, map[string]interface{}{
		"datasetId":       testDatasetID,
		"deleteRecordIds": nil,
		"records":         []interface{}{map[string]interface{}{"input": "hello"}},
		"message":         "replace all records",
	}, lastRequest.Variables["records"])
	assert.Equal(t, testDatasetID, result.DatasetId)
	assert.Equal(t, testVersionID, result.VersionId)
}

func TestUnitAimDatasetUpsertRecords_InsertAfterZeroPrepends(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testUpsertRecordsResponseJSON, http.StatusOK)

	afterID := 0
	_, err := client.AimDatasetUpsertRecords(AimDatasetUpsertRecordsInput{
		DatasetId: testDatasetID,
		Insert: &AimDatasetInsertRecordInput{
			AfterId: &afterID,
			Records: []AimDatasetRecordInput{{Input: "hello"}},
		},
	})
	require.NoError(t, err)

	assert.Equal(t, map[string]interface{}{
		"datasetId":       testDatasetID,
		"deleteRecordIds": nil,
		"insert": map[string]interface{}{
			"afterId": float64(0),
			"records": []interface{}{map[string]interface{}{"input": "hello"}},
		},
	}, lastRequest.Variables["records"])
}

func TestUnitAimDatasetUpsertRecords_InsertWithoutAfterIdAppends(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testUpsertRecordsResponseJSON, http.StatusOK)

	_, err := client.AimDatasetUpsertRecords(AimDatasetUpsertRecordsInput{
		DatasetId: testDatasetID,
		Insert: &AimDatasetInsertRecordInput{
			Records: []AimDatasetRecordInput{{Input: "hello"}},
		},
	})
	require.NoError(t, err)

	assert.Equal(t, map[string]interface{}{
		"datasetId":       testDatasetID,
		"deleteRecordIds": nil,
		"insert": map[string]interface{}{
			"records": []interface{}{map[string]interface{}{"input": "hello"}},
		},
	}, lastRequest.Variables["records"])
}

func TestUnitAimDatasetUpsertRecords_DeleteRecordIds(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testUpsertRecordsResponseJSON, http.StatusOK)

	_, err := client.AimDatasetUpsertRecords(AimDatasetUpsertRecordsInput{
		DatasetId:       testDatasetID,
		DeleteRecordIds: []int{3, 5},
	})
	require.NoError(t, err)

	assert.Equal(t, map[string]interface{}{
		"datasetId":       testDatasetID,
		"deleteRecordIds": []interface{}{float64(3), float64(5)},
	}, lastRequest.Variables["records"])
}

func TestUnitGetRecords(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testRecordsResponseJSON, http.StatusOK)

	result, err := client.GetRecords(11859098, testDatasetID, nil, nil, testVersionID)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, map[string]interface{}{
		"accountID":    float64(11859098),
		"aimDatasetId": testDatasetID,
		"versionId":    testVersionID,
		"cursor":       nil,
		"recordIds":    nil,
	}, lastRequest.Variables)

	assert.Equal(t, "next-page-cursor", result.NextCursor)
	assert.Equal(t, 9000, result.TotalCount)
	require.Len(t, result.Records, 2)

	assert.Equal(t, 1, result.Records[0].ID)
	assert.Equal(t, map[string]interface{}{"prompt": "hello"}, result.Records[0].Input)
	assert.Equal(t, "hi", result.Records[0].Expected)
	assert.Equal(t, "greeting", result.Records[0].Context)
	assert.Equal(t, map[string]interface{}{"lang": "en"}, result.Records[0].AdditionalFields)

	assert.Equal(t, 2, result.Records[1].ID)
	assert.Equal(t, []interface{}{map[string]interface{}{"role": "user", "content": "hello"}}, result.Records[1].Input)
}

func TestUnitGetRecords_SendsCursorAndRecordIds(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testRecordsResponseJSON, http.StatusOK)

	cursor := "current-page-cursor"
	_, err := client.GetRecords(11859098, testDatasetID, &cursor, []int{1, 2}, testVersionID)
	require.NoError(t, err)

	assert.Contains(t, lastRequest.Query, "account(id: $accountID)")
	assert.Contains(t, lastRequest.Query, "cursor: $cursor")
	assert.Equal(t, cursor, lastRequest.Variables["cursor"])
	assert.Equal(t, []interface{}{float64(1), float64(2)}, lastRequest.Variables["recordIds"])
}

func TestUnitAimonitoring_ReturnsNerdGraphError(t *testing.T) {
	t.Parallel()

	errorResponseJSON := `{
		"errors": [
			{"message": "Not authorized to access dataset"}
		]
	}`

	afterID := 0
	cursor := "current-page-cursor"

	tests := map[string]func(client Aimonitoring) (interface{}, error){
		"AimDatasetCreate": func(client Aimonitoring) (interface{}, error) {
			return client.AimDatasetCreate(AimDatasetCreateInput{Name: "PII redaction test"})
		},
		"AimDatasetCreateFromCsv": func(client Aimonitoring) (interface{}, error) {
			return client.AimDatasetCreateFromCsv(AimDatasetCreateFromCsvInput{Name: "PII redaction test"})
		},
		"AimDatasetUpdate": func(client Aimonitoring) (interface{}, error) {
			return client.AimDatasetUpdate(AimDatasetUpdateInput{DatasetId: testDatasetID})
		},
		"AimDatasetUpsertRecords": func(client Aimonitoring) (interface{}, error) {
			return client.AimDatasetUpsertRecords(AimDatasetUpsertRecordsInput{
				DatasetId: testDatasetID,
				Insert:    &AimDatasetInsertRecordInput{AfterId: &afterID},
			})
		},
		"AimDatasetDelete": func(client Aimonitoring) (interface{}, error) {
			return client.AimDatasetDelete(AimDatasetDeleteInput{DatasetId: testDatasetID})
		},
		"AimDatasetDeleteVersion": func(client Aimonitoring) (interface{}, error) {
			return client.AimDatasetDeleteVersion(AimDatasetDeleteVersionInput{DatasetId: testDatasetID, VersionId: testVersionID})
		},
		"GetEntitySearch": func(client Aimonitoring) (interface{}, error) {
			return client.GetEntitySearch(&cursor, "type = 'AIM_DATASET'")
		},
		"GetRecords": func(client Aimonitoring) (interface{}, error) {
			return client.GetRecords(11859098, testDatasetID, &cursor, []int{1}, testVersionID)
		},
	}

	for name, call := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, _ := newMockResponseCapturingRequest(t, errorResponseJSON, http.StatusOK)

			result, err := call(client)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "Not authorized to access dataset")
			assert.Nil(t, result)
		})
	}
}

// Fields a customer API key cannot read: the generated queries must not ask for them, or NerdGraph rejects
// the whole query. They are listed under exclude_fields of both the entity and entitySearch endpoints.
var unreadableEntityFields = []string{
	// provider configs
	"providerType", "url", "apiKey", "apiKeyMasked", "allowlistedModels",
	// custom evaluations
	"prompt", "rubrics", "evaluationScope", "modelConfig", "providerConfig", "criteriaConfig", "scorePolarity", "lastCompletedStep",
}

func assertQueryAsksForNoUnreadableFields(t *testing.T, query string) {
	t.Helper()

	for _, field := range unreadableEntityFields {
		assert.False(t, regexp.MustCompile(`\b`+field+`\b`).MatchString(query), "the query must not ask for %q", field)
	}
}

const (
	testEvaluationConfigID = "MTE4NTkwOTh8TkdFUHxBSV9FVkFMVUFUSU9OX0NPTkZJR3wwMWEyNzdlOC0wMDAxLTdmNDktYmMxOC0wOGUzNGI3YTU5ODM"
	testCustomEvalID       = "MTE4NTkwOTh8TkdFUHxDVVNUT01fRVZBTFVBVElPTnwwMWExODZmYy0wMDAyLTdmNDktYmMxOC0wOGUzNGI3YTU5ODM"
)

var (
	testEvaluationConfigEntityResponseJSON = `{
		"data": {
			"actor": {
				"entityManagement": {
					"entity": {
						"__typename": "EntityManagementAiEvaluationConfigEntity",
						"id": "` + testEvaluationConfigID + `",
						"name": "Evaluation config",
						"type": "AI_EVALUATION_CONFIG",
						"enabled": true,
						"scope": {"id": "11859098", "type": "ACCOUNT"},
						"managedEvaluationsEntity": {
							"id": "managed-id",
							"evaluations": [
								{"evaluationType": "TOXICITY", "enabled": true, "threshold": 0.5, "additionalParameters": []},
								{"evaluationType": "ANSWER_RELEVANCY", "enabled": false, "threshold": 0.7, "additionalParameters": [{"key": "mode", "value": "strict"}]}
							]
						}
					}
				}
			}
		}
	}`

	testCustomEvaluationEntityResponseJSON = `{
		"data": {
			"actor": {
				"entityManagement": {
					"entity": {
						"__typename": "EntityManagementCustomEvaluationEntity",
						"id": "` + testCustomEvalID + `",
						"name": "Refund judge",
						"type": "CUSTOM_EVALUATION",
						"description": "scores refund answers",
						"enabled": true,
						"scope": {"id": "11859098", "type": "ACCOUNT"},
						"tags": [{"key": "team", "values": ["aim"]}]
					}
				}
			}
		}
	}`

	testCustomEvaluationSearchResponseJSON = `{
		"data": {
			"actor": {
				"entityManagement": {
					"entitySearch": {
						"entities": [
							{"__typename": "EntityManagementCustomEvaluationEntity", "id": "` + testCustomEvalID + `", "name": "Refund judge", "type": "CUSTOM_EVALUATION", "enabled": true, "scope": {"id": "11859098", "type": "ACCOUNT"}},
							{"__typename": "EntityManagementCustomEvaluationEntity", "id": "second-id", "name": "Tone judge", "type": "CUSTOM_EVALUATION", "enabled": false, "scope": {"id": "11859098", "type": "ACCOUNT"}}
						],
						"nextCursor": "next-page-cursor"
					}
				}
			}
		}
	}`
)

func TestUnitGetEntity_AiEvaluationConfig(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testEvaluationConfigEntityResponseJSON, http.StatusOK)

	result, err := client.GetEntity(testEvaluationConfigID)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, testEvaluationConfigID, lastRequest.Variables["id"])
	assert.Contains(t, lastRequest.Query, "entity(")
	assertQueryAsksForNoUnreadableFields(t, lastRequest.Query)

	// The managed evaluations config uses the same names a custom evaluation hides, so they are asked for here.
	assert.Contains(t, lastRequest.Query, "managedEvaluationsEntity")
	assert.Contains(t, lastRequest.Query, "evaluationType")
	assert.Contains(t, lastRequest.Query, "threshold")

	config, ok := (*result).(*EntityManagementAiEvaluationConfigEntity)
	require.True(t, ok, "expected *EntityManagementAiEvaluationConfigEntity, got %T", *result)

	assert.Equal(t, testEvaluationConfigID, config.ID)
	assert.Equal(t, "Evaluation config", config.Name)
	assert.Equal(t, EntityManagementScopedReference{ID: "11859098", Type: EntityManagementEntityScopeTypes.ACCOUNT}, config.Scope)
	assert.True(t, config.Enabled)

	evals := config.ManagedEvaluationsEntity.Evaluations
	require.Len(t, evals, 2)
	assert.Equal(t, EntityManagementManagedEvaluationType("TOXICITY"), evals[0].EvaluationType)
	assert.True(t, evals[0].Enabled)
	assert.InDelta(t, 0.5, evals[0].Threshold, 0.0001)
	assert.Equal(t, EntityManagementManagedEvaluationType("ANSWER_RELEVANCY"), evals[1].EvaluationType)
	assert.False(t, evals[1].Enabled)
	assert.Equal(t, []EntityManagementAdditionalParameter{{Key: "mode", Value: "strict"}}, evals[1].AdditionalParameters)
}

func TestUnitGetEntity_CustomEvaluation(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testCustomEvaluationEntityResponseJSON, http.StatusOK)

	result, err := client.GetEntity(testCustomEvalID)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, testCustomEvalID, lastRequest.Variables["id"])
	assertQueryAsksForNoUnreadableFields(t, lastRequest.Query)

	evaluation, ok := (*result).(*EntityManagementCustomEvaluationEntity)
	require.True(t, ok, "expected *EntityManagementCustomEvaluationEntity, got %T", *result)

	assert.Equal(t, testCustomEvalID, evaluation.ID)
	assert.Equal(t, "Refund judge", evaluation.Name)
	assert.Equal(t, "scores refund answers", evaluation.Description)
	assert.True(t, evaluation.Enabled)
	assert.Equal(t, EntityManagementScopedReference{ID: "11859098", Type: EntityManagementEntityScopeTypes.ACCOUNT}, evaluation.Scope)
	assert.Equal(t, []EntityManagementTag{{Key: "team", Values: []string{"aim"}}}, evaluation.Tags)
}

func TestUnitGetEntitySearch_CustomEvaluations(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testCustomEvaluationSearchResponseJSON, http.StatusOK)

	result, err := client.GetEntitySearch(nil, "type = 'CUSTOM_EVALUATION'")
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, "type = 'CUSTOM_EVALUATION'", lastRequest.Variables["query"])
	assertQueryAsksForNoUnreadableFields(t, lastRequest.Query)

	assert.Equal(t, "next-page-cursor", result.NextCursor)
	require.Len(t, result.Entities, 2)

	first, ok := result.Entities[0].(*EntityManagementCustomEvaluationEntity)
	require.True(t, ok, "expected *EntityManagementCustomEvaluationEntity, got %T", result.Entities[0])
	assert.Equal(t, testCustomEvalID, first.ID)
	assert.Equal(t, "Refund judge", first.Name)
	assert.True(t, first.Enabled)

	second, ok := result.Entities[1].(*EntityManagementCustomEvaluationEntity)
	require.True(t, ok)
	assert.Equal(t, "Tone judge", second.Name)
	assert.False(t, second.Enabled)
}

func TestUnitGetEntitySearch_ProviderConfigsAskForNoUnreadableFields(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testProviderConfigSearchResponseJSON, http.StatusOK)

	_, err := client.GetEntitySearch(nil, "type = 'AI_PROVIDER_CONFIG'")
	require.NoError(t, err)

	assertQueryAsksForNoUnreadableFields(t, lastRequest.Query)
}

// fragmentBodies returns the selection set of every `... on <typeName> { ... }` fragment in a query.
func fragmentBodies(t *testing.T, query, typeName string) []string {
	t.Helper()

	marker := "... on " + typeName + " {"

	var bodies []string

	for from := 0; ; {
		i := strings.Index(query[from:], marker)
		if i < 0 {
			return bodies
		}

		start := from + i + len(marker)
		depth := 1

		end := start
		for ; end < len(query) && depth > 0; end++ {
			switch query[end] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}

		require.Zero(t, depth, "unbalanced braces in the %s fragment", typeName)

		bodies = append(bodies, query[start:end-1])
		from = end
	}
}

// evaluationType and threshold are not readable by a customer API key on a custom evaluation, but they cannot be
// listed under exclude_fields: the managed evaluations config has fields with the same names, which must stay.
// So they are removed from the custom evaluation fragment by hand after regenerating (see the WARNING above the
// aimonitoring package in .tutone.yml), and this test fails if a regeneration brings them back.
func TestUnitQueries_CustomEvaluationFragmentHasNoEvaluationTypeOrThreshold(t *testing.T) {
	t.Parallel()

	queries := map[string]string{
		"getEntityQuery":       getEntityQuery,
		"getEntitySearchQuery": getEntitySearchQuery,
	}

	for name, query := range queries {
		query := query

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fragments := fragmentBodies(t, query, "EntityManagementCustomEvaluationEntity")
			require.NotEmpty(t, fragments, "the query has no EntityManagementCustomEvaluationEntity fragment, so this test would check nothing")

			for i, fragment := range fragments {
				for _, field := range []string{"evaluationType", "threshold"} {
					assert.False(t, regexp.MustCompile(`\b`+field+`\b`).MatchString(fragment),
						"fragment %d of the custom evaluation in %s asks for %q: remove it after regenerating", i+1, name, field)
				}
			}
		})
	}

	// The managed evaluations config keeps them: the check above must not be satisfied by removing them everywhere.
	for name, query := range queries {
		fragments := fragmentBodies(t, query, "EntityManagementAiEvaluationConfigEntity")
		require.NotEmpty(t, fragments, "%s has no EntityManagementAiEvaluationConfigEntity fragment", name)

		joined := strings.Join(fragments, "\n")
		assert.Contains(t, joined, "evaluationType", "%s: the managed evaluations config needs evaluationType", name)
		assert.Contains(t, joined, "threshold", "%s: the managed evaluations config needs threshold", name)
	}
}

const (
	testPlaygroundEntityGUID = "MTE4NTkwOTh8TkdFUHxBSV9QTEFZR1JPVU5EfDAxYTM4MTVhLTAwMDEtN2Y0OS1iYzE4LTA4ZTM0YjdhNTk4Mw"
	testPlaygroundRunID      = "8e1685e7-b64e-4865-b3bc-b4166e69d608"
)

var (
	testRunPlaygroundResponseJSON = `{"data": {"aiPlaygroundRunPlayground": {"runId": "` + testPlaygroundRunID + `"}}}`

	testPlaygroundSearchResponseJSON = `{
		"data": {
			"actor": {
				"entityManagement": {
					"entitySearch": {
						"entities": [
							{"__typename": "EntityManagementAiPlaygroundEntity", "id": "` + testPlaygroundEntityGUID + `", "name": "123:11859098:defaultconfig", "type": "AI_PLAYGROUND", "scope": {"id": "11859098", "type": "ACCOUNT"}, "versionCount": 2},
							{"__typename": "EntityManagementAiPlaygroundEntity", "id": "other-id", "name": "456:11859098:defaultconfig", "type": "AI_PLAYGROUND", "scope": {"id": "11859098", "type": "ACCOUNT"}}
						],
						"nextCursor": "next-page-cursor"
					}
				}
			}
		}
	}`
)

func testRunPlaygroundInput() AiPlaygroundRunPlaygroundInput {
	return AiPlaygroundRunPlaygroundInput{
		PlaygroundEntityGUID: testPlaygroundEntityGUID,
		Evaluators:           []string{"TOXICITY"},
		Variations: []AiPlaygroundPlaygroundVariationInput{{
			VariationId: "variant_1",
			LabelName:   "Variant A",
			ProviderId:  "provider-id",
			ModelId:     "gpt-4o",
			ModelParams: []AiPlaygroundPlaygroundModelParam{{Key: "temperature", Value: "0.2"}},
			Messages:    []AiPlaygroundPlaygroundMessageInput{{Role: "USER", Content: "Say {{word}}"}},
		}},
		Inputs: []AiPlaygroundPlaygroundInputRow{{
			InputId: "input_1",
			Values:  []AiPlaygroundPlaygroundVariableValue{{Name: "word", Value: "hi"}},
		}},
	}
}

func TestUnitAiPlaygroundRunPlayground(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testRunPlaygroundResponseJSON, http.StatusOK)

	result, err := client.AiPlaygroundRunPlayground(testRunPlaygroundInput())
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, testPlaygroundRunID, result.RunId)

	assert.Contains(t, lastRequest.Query, "aiPlaygroundRunPlayground(")
	assert.Contains(t, lastRequest.Query, "runId")

	run, ok := lastRequest.Variables["run"].(map[string]interface{})
	require.True(t, ok, "the argument is named run, not input")

	assert.Equal(t, testPlaygroundEntityGUID, run["playgroundEntityGuid"])
	assert.Equal(t, []interface{}{"TOXICITY"}, run["evaluators"])
	assert.NotContains(t, run, "dataset", "a run without a dataset must not send an empty dataset object")

	variations, ok := run["variations"].([]interface{})
	require.True(t, ok)
	require.Len(t, variations, 1)
	assert.Equal(t, map[string]interface{}{
		"variationId": "variant_1",
		"labelName":   "Variant A",
		"providerId":  "provider-id",
		"modelId":     "gpt-4o",
		"modelParams": []interface{}{map[string]interface{}{"key": "temperature", "value": "0.2"}},
		"messages":    []interface{}{map[string]interface{}{"role": "USER", "content": "Say {{word}}"}},
	}, variations[0])

	assert.Equal(t, []interface{}{map[string]interface{}{
		"inputId": "input_1",
		"values":  []interface{}{map[string]interface{}{"name": "word", "value": "hi"}},
	}}, run["inputs"])
}

func TestUnitAiPlaygroundRunPlayground_WithADataset(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testRunPlaygroundResponseJSON, http.StatusOK)

	in := testRunPlaygroundInput()
	in.Inputs = nil
	in.Dataset = &AiPlaygroundPlaygroundDatasetInput{DatasetEntityGUID: testDatasetID, DatasetEntityVersion: testVersionID, Rows: []string{"0", "1"}}

	_, err := client.AiPlaygroundRunPlayground(in)
	require.NoError(t, err)

	run := lastRequest.Variables["run"].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{
		"datasetEntityGuid":    testDatasetID,
		"datasetEntityVersion": testVersionID,
		"rows":                 []interface{}{"0", "1"},
	}, run["dataset"])
	assert.NotContains(t, run, "inputs", "typed inputs are left out when a dataset gives the rows")
}

func TestUnitAiPlaygroundRunPlayground_Error(t *testing.T) {
	t.Parallel()

	client, _ := newMockResponseCapturingRequest(t, `{"errors": [{"message": "playground not found"}]}`, http.StatusOK)

	result, err := client.AiPlaygroundRunPlayground(testRunPlaygroundInput())
	require.Error(t, err)
	assert.ErrorContains(t, err, "playground not found")
	assert.Nil(t, result)
}

func TestUnitGetAiPlaygroundEntitySearch(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testPlaygroundSearchResponseJSON, http.StatusOK)

	result, err := client.GetAiPlaygroundEntitySearch(nil)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Contains(t, lastRequest.Query, "type = 'AI_PLAYGROUND'")
	assert.Contains(t, lastRequest.Query, "cursor: $cursor")
	assert.Nil(t, lastRequest.Variables["cursor"], "the first page has no cursor")
	assertQueryAsksForNoUnreadableFields(t, lastRequest.Query)

	assert.Equal(t, "next-page-cursor", result.NextCursor)
	require.Len(t, result.Entities, 2)

	assert.Equal(t, AiPlaygroundEntity{
		ID:    testPlaygroundEntityGUID,
		Name:  "123:11859098:defaultconfig",
		Scope: EntityManagementScopedReference{ID: "11859098", Type: EntityManagementEntityScopeTypes.ACCOUNT},
	}, result.Entities[0])
	assert.Equal(t, "456:11859098:defaultconfig", result.Entities[1].Name)
}

func TestUnitGetAiPlaygroundEntitySearch_SendsCursorVariable(t *testing.T) {
	t.Parallel()

	client, lastRequest := newMockResponseCapturingRequest(t, testPlaygroundSearchResponseJSON, http.StatusOK)

	cursor := "current-page-cursor"
	_, err := client.GetAiPlaygroundEntitySearch(&cursor)
	require.NoError(t, err)

	assert.Equal(t, cursor, lastRequest.Variables["cursor"])
}

func TestUnitGetAiPlaygroundEntitySearch_NoPlaygrounds(t *testing.T) {
	t.Parallel()

	client, _ := newMockResponseCapturingRequest(t, `{"data": {"actor": {"entityManagement": {"entitySearch": {"entities": [], "nextCursor": null}}}}}`, http.StatusOK)

	result, err := client.GetAiPlaygroundEntitySearch(nil)
	require.NoError(t, err)
	assert.Empty(t, result.Entities)
	assert.Empty(t, result.NextCursor)
}

func TestUnitGetAiPlaygroundEntitySearch_Error(t *testing.T) {
	t.Parallel()

	client, _ := newMockResponseCapturingRequest(t, `{"errors": [{"message": "boom"}]}`, http.StatusOK)

	result, err := client.GetAiPlaygroundEntitySearch(nil)
	require.Error(t, err)
	assert.ErrorContains(t, err, "boom")
	assert.Nil(t, result)
}

// EntityManagementAiPlaygroundEntity must stay out of the shared entity queries. Its latestVersionId is nullable
// there and non-null on the dataset entities, and NerdGraph rejects a query that selects both with
// "FieldsConflict ... 'latestVersionId' : fields have different nullability shapes", which broke every entity query
// (datasets, model providers, evaluators) when it was listed under include_implementations. A mocked response
// cannot show that, so this checks the query text; the playground search has its own query.
func TestUnitSharedQueriesDoNotSelectThePlaygroundEntity(t *testing.T) {
	t.Parallel()

	for name, query := range map[string]string{
		"getEntityQuery":       getEntityQuery,
		"getEntitySearchQuery": getEntitySearchQuery,
	} {
		assert.False(t, strings.Contains(query, "EntityManagementAiPlaygroundEntity"),
			"%s selects EntityManagementAiPlaygroundEntity: remove it from include_implementations in .tutone.yml (FieldsConflict on latestVersionId)", name)
	}

	assert.True(t, strings.Contains(getAiPlaygroundEntitySearchQuery, "EntityManagementAiPlaygroundEntity"))
}
