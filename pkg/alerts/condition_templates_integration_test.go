//go:build integration
// +build integration

package alerts

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	mock "github.com/newrelic/newrelic-client-go/v2/pkg/testhelpers"
)

const (
	// A create request can take up to 10 minutes to generate its thresholds.
	conditionRequestPollTimeout  = 11 * time.Minute
	conditionRequestPollInterval = 5 * time.Second
)

// apmApplicationStandards matches the standards for APM applications.
var apmApplicationStandards = AlertsStandardFilterInput{
	EntityDomainType: &AlertsStandardEntityDomainTypeInput{
		In: []DomainTypeInput{{Domain: "APM", Type: "APPLICATION"}},
	},
}

func TestIntegrationStandardsSearch(t *testing.T) {
	t.Parallel()

	testAccountID, err := mock.GetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	client := newIntegrationTestClient(t)
	first := 1

	page, err := client.StandardsSearch(testAccountID, apmApplicationStandards, nil, &first)
	require.NoError(t, err)
	require.NotNil(t, page)
	require.Len(t, page.Items, 1)
	require.Greater(t, page.TotalCount, 1)

	standard := page.Items[0]
	require.NotEmpty(t, standard.ID)
	require.NotEmpty(t, standard.Name)
	require.Equal(t, DomainType{Domain: "APM", Type: "APPLICATION"}, standard.EntityDomainType)
	require.NotEmpty(t, standard.ConditionTemplates)
	for _, template := range standard.ConditionTemplates {
		require.NotEmpty(t, template.ID)
		require.NotEmpty(t, template.Name)
		require.Positive(t, template.Version)
	}

	require.NotNil(t, page.NextCursor)
	next, err := client.StandardsSearch(testAccountID, apmApplicationStandards, page.NextCursor, &first)
	require.NoError(t, err)
	require.Len(t, next.Items, 1)
	require.NotEqual(t, standard.ID, next.Items[0].ID)
}

func TestIntegrationCreateConditionFromTemplate(t *testing.T) {
	t.Parallel()

	testAccountID, err := mock.GetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	var (
		randStr       = mock.RandSeq(5)
		conditionName = fmt.Sprintf("test-template-condition-%s", randStr)
	)

	client := newIntegrationTestClient(t)
	template := responseTimeTemplate(t, client, testAccountID)

	policy, err := client.CreatePolicyMutation(testAccountID, AlertsPolicyInput{
		IncidentPreference: AlertsIncidentPreferenceTypes.PER_POLICY,
		Name:               fmt.Sprintf("test-alert-policy-%s", randStr),
	})
	require.NoError(t, err)
	defer func() {
		if _, err := client.DeletePolicyMutation(testAccountID, policy.ID); err != nil {
			t.Logf("error cleaning up alert policy %s (%s): %s", policy.ID, policy.Name, err)
		}
	}()

	// Only the name changes: the rest, terms included, comes from the template.
	request, err := client.CreateConditionFromTemplate(testAccountID, policy.ID,
		AlertsConditionTemplateReferenceInput{ID: template.ID, Version: template.Version},
		AlertsConditionInput{Name: &conditionName})
	requireNoGraphQLError(t, err)
	require.NotNil(t, request)
	require.NotEmpty(t, request.RequestID)

	finished := waitForConditionRequest(t, client, testAccountID, request.RequestID)
	require.Equal(t, AlertsConditionRequestStatusTypes.SUCCEEDED, finished.Status, "request error: %+v", finished.Error)
	require.Nil(t, finished.Error)
	require.NotNil(t, finished.ConditionID)
	defer func() {
		if _, err := client.DeleteNrqlConditionMutation(testAccountID, *finished.ConditionID); err != nil {
			t.Logf("error cleaning up condition %s: %s", *finished.ConditionID, err)
		}
	}()

	condition, err := client.GetNrqlConditionQuery(testAccountID, *finished.ConditionID)
	require.NoError(t, err)
	require.NotNil(t, condition)
	require.Equal(t, conditionName, condition.Name)
	require.Equal(t, policy.ID, condition.PolicyID)
	require.NotEmpty(t, condition.Nrql.Query)
	require.NotEmpty(t, condition.Terms)
}

func TestIntegrationCreateConditionFromTemplate_UnknownTemplate(t *testing.T) {
	t.Parallel()

	testAccountID, err := mock.GetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	randStr := mock.RandSeq(5)
	client := newIntegrationTestClient(t)

	policy, err := client.CreatePolicyMutation(testAccountID, AlertsPolicyInput{
		IncidentPreference: AlertsIncidentPreferenceTypes.PER_POLICY,
		Name:               fmt.Sprintf("test-alert-policy-%s", randStr),
	})
	require.NoError(t, err)
	defer func() {
		if _, err := client.DeletePolicyMutation(testAccountID, policy.ID); err != nil {
			t.Logf("error cleaning up alert policy %s (%s): %s", policy.ID, policy.Name, err)
		}
	}()

	request, err := client.CreateConditionFromTemplate(testAccountID, policy.ID,
		AlertsConditionTemplateReferenceInput{ID: "999999999", Version: 1}, AlertsConditionInput{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "Template 999999999 version 1 does not exist")
	require.Nil(t, request)
}

func TestIntegrationGetConditionRequest_Unknown(t *testing.T) {
	t.Parallel()

	testAccountID, err := mock.GetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	client := newIntegrationTestClient(t)

	request, err := client.GetConditionRequest(testAccountID, "999999999999")
	require.NoError(t, err)
	require.Nil(t, request)
}

// responseTimeTemplate returns the New Relic template of the APM application response time standard.
func responseTimeTemplate(t *testing.T, client Alerts, accountID int) AlertsConditionTemplate {
	t.Helper()

	filter := apmApplicationStandards
	filter.Key = &AlertsStandardKeyInput{In: []string{"response_time"}}

	page, err := client.StandardsSearch(accountID, filter, nil, nil)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, "response_time", *page.Items[0].Key)

	for _, template := range page.Items[0].ConditionTemplates {
		if template.Key != nil && *template.Key == "new_relic" {
			return template
		}
	}
	require.FailNow(t, "the response time standard has no new_relic template")
	return AlertsConditionTemplate{}
}

// requireNoGraphQLError fails the test if err is set, naming the fields NerdGraph rejected: err's message
// leaves them out.
func requireNoGraphQLError(t *testing.T, err error) {
	t.Helper()

	var validationErrors []string
	var graphQLErr *GraphQLErrorResponse
	if errors.As(err, &graphQLErr) {
		for _, e := range graphQLErr.Errors {
			for _, v := range e.Extensions.ValidationErrors {
				validationErrors = append(validationErrors, fmt.Sprintf("%s: %s", v.Name, v.Reason))
			}
		}
	}
	require.NoError(t, err, "validation errors: %v", validationErrors)
}

// waitForConditionRequest polls a condition create request until it's no longer in progress.
func waitForConditionRequest(t *testing.T, client Alerts, accountID int, requestID string) *AlertsConditionRequest {
	t.Helper()

	deadline := time.Now().Add(conditionRequestPollTimeout)
	for {
		request, err := client.GetConditionRequest(accountID, requestID)
		require.NoError(t, err)
		require.NotNil(t, request, "request %s not found", requestID)
		if request.Status != AlertsConditionRequestStatusTypes.IN_PROGRESS {
			return request
		}
		require.True(t, time.Now().Before(deadline), "request %s still in progress after %s", requestID,
			conditionRequestPollTimeout)
		time.Sleep(conditionRequestPollInterval)
	}
}
