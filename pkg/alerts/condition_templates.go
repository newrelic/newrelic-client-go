package alerts

import (
	"context"
)

// AlertsStandard represents a Smart Alerts standard, with its condition templates.
type AlertsStandard struct {
	ID                 string                    `json:"id"`
	Key                *string                   `json:"key,omitempty"`
	EntityDomainType   DomainType                `json:"entityDomainType"`
	Name               string                    `json:"name"`
	ConditionTemplates []AlertsConditionTemplate `json:"conditionTemplates"`
}

// DomainType represents an entity domain and type.
type DomainType struct {
	Domain string `json:"domain"`
	Type   string `json:"type"`
}

// DomainTypeInput represents the input for an entity domain and type.
type DomainTypeInput struct {
	Domain string `json:"domain"`
	Type   string `json:"type"`
}

// AlertsStandardFilterInput represents the filter for StandardsSearch.
type AlertsStandardFilterInput struct {
	EntityDomainType *AlertsStandardEntityDomainTypeInput `json:"entityDomainType,omitempty"`
	Key              *AlertsStandardKeyInput              `json:"key,omitempty"`
}

// AlertsStandardEntityDomainTypeInput represents a filter on a standard's entity domain and type.
type AlertsStandardEntityDomainTypeInput struct {
	In []DomainTypeInput `json:"in,omitempty"`
}

// AlertsStandardKeyInput represents a filter on a standard's key.
type AlertsStandardKeyInput struct {
	In []string `json:"in,omitempty"`
}

// AlertsStandardsSearchResultSet represents a page of StandardsSearch results.
type AlertsStandardsSearchResultSet struct {
	Items      []AlertsStandard `json:"items"`
	NextCursor *string          `json:"nextCursor,omitempty"`
	TotalCount int              `json:"totalCount"`
}

// AlertsConditionTemplate represents a Smart Alerts condition template.
type AlertsConditionTemplate struct {
	ID      string  `json:"id"`
	Key     *string `json:"key,omitempty"`
	Version int     `json:"version"`
	Name    string  `json:"name"`
}

// AlertsConditionRequest represents a request to create an alert condition from a template. NerdGraph
// has a type per status (AlertsInProgressConditionRequest, AlertsSucceededConditionRequest and
// AlertsFailedConditionRequest), and their fields decode into this one struct.
type AlertsConditionRequest struct {
	RequestID string                       `json:"requestId"`
	Status    AlertsConditionRequestStatus `json:"status,omitempty"`
	// Error is set only when Status is FAILED.
	Error *AlertsConditionRequestError `json:"error,omitempty"`
	// ConditionID is set only when Status is SUCCEEDED.
	ConditionID *string `json:"conditionId,omitempty"`
}

// AlertsConditionRequestError represents the error of a failed condition create request.
type AlertsConditionRequestError struct {
	Code    AlertsConditionRequestErrorCode `json:"code"`
	Message string                          `json:"message"`
}

// AlertsConditionRequestErrorCode - The error codes of a failed condition create request.
type AlertsConditionRequestErrorCode string

// AlertsConditionRequestErrorCodeTypes enumerates AlertsConditionRequestErrorCode.
var AlertsConditionRequestErrorCodeTypes = struct {
	TIMED_OUT      AlertsConditionRequestErrorCode
	INTERNAL_ERROR AlertsConditionRequestErrorCode
}{
	TIMED_OUT:      "TIMED_OUT",
	INTERNAL_ERROR: "INTERNAL_ERROR",
}

// AlertsConditionRequestStatus - The statuses of a condition create request.
type AlertsConditionRequestStatus string

// AlertsConditionRequestStatusTypes enumerates AlertsConditionRequestStatus.
var AlertsConditionRequestStatusTypes = struct {
	IN_PROGRESS AlertsConditionRequestStatus
	SUCCEEDED   AlertsConditionRequestStatus
	FAILED      AlertsConditionRequestStatus
}{
	IN_PROGRESS: "IN_PROGRESS",
	SUCCEEDED:   "SUCCEEDED",
	FAILED:      "FAILED",
}

// AlertsConditionTemplateReferenceInput represents the input for a condition template version.
type AlertsConditionTemplateReferenceInput struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

// AlertsConditionInput represents the input for creating a condition from a template. Fields left nil
// take the template's values.
type AlertsConditionInput struct {
	Name        *string                    `json:"name,omitempty"`
	Description *string                    `json:"description,omitempty"`
	Data        *AlertsConditionDataInput  `json:"data,omitempty"`
	Terms       *AlertsConditionTermsInput `json:"terms,omitempty"`
	Alerts      *AlertsAlertBehaviorInput  `json:"alerts,omitempty"`
}

// AlertsConditionDataInput represents the input for a condition's data.
type AlertsConditionDataInput struct {
	Nrql *AlertsNrqlConditionDataInput `json:"nrql,omitempty"`
}

// AlertsNrqlConditionDataInput represents the input for a condition's NRQL query and window.
type AlertsNrqlConditionDataInput struct {
	Query  *string                 `json:"query,omitempty"`
	Window *AlertsQueryWindowInput `json:"window,omitempty"`
}

// AlertsQueryWindowInput represents the input for a condition's aggregation window.
type AlertsQueryWindowInput struct {
	Size *int `json:"size,omitempty"`
}

// AlertsConditionTermsInput represents the input for a condition's terms.
type AlertsConditionTermsInput struct {
	StaticTerms []AlertsStaticConditionTermInput `json:"staticTerms,omitempty"`
}

// AlertsStaticConditionTermInput represents the input for a condition's static term.
type AlertsStaticConditionTermInput struct {
	Priority            NrqlConditionPriority                    `json:"priority"`
	ThresholdDuration   *int                                     `json:"thresholdDuration,omitempty"`
	ThresholdGeneration *AlertsConditionThresholdGenerationInput `json:"thresholdGeneration,omitempty"`
	// UserDefinedThresholds is a pointer so that a pointer to an empty slice is sent, clearing them.
	UserDefinedThresholds *[]AlertsScopedThresholdInput `json:"userDefinedThresholds,omitempty"`
}

// AlertsConditionThresholdGenerationInput represents the input for how a term's thresholds are
// generated. The numbers are pointers so that an explicit 0 is sent.
type AlertsConditionThresholdGenerationInput struct {
	Multiplier     *float64 `json:"multiplier,omitempty"`
	MinValue       *float64 `json:"minValue,omitempty"`
	MaxValue       *float64 `json:"maxValue,omitempty"`
	ThresholdScope []string `json:"thresholdScope,omitempty"`
}

// AlertsAlertBehaviorInput represents the input for a condition's incident settings.
type AlertsAlertBehaviorInput struct {
	TitleTemplate *string `json:"titleTemplate,omitempty"`
}

// AlertsScopedThresholdInput represents the input for a threshold on the signals matching its facets.
type AlertsScopedThresholdInput struct {
	Facets    []AlertsFacetValueInput `json:"facets"`
	Threshold float64                 `json:"threshold"`
}

// AlertsFacetValueInput represents the input for a facet's value. A nil Value is sent as null.
type AlertsFacetValueInput struct {
	Name  string  `json:"name"`
	Value *string `json:"value"`
}

// StandardsSearch returns a page of the standards matching the filter. Pass the previous page's
// NextCursor as cursor for the next page.
func (a *Alerts) StandardsSearch(
	accountID int,
	filter AlertsStandardFilterInput,
	cursor *string,
	first *int,
) (*AlertsStandardsSearchResultSet, error) {
	return a.StandardsSearchWithContext(context.Background(), accountID, filter, cursor, first)
}

// StandardsSearchWithContext returns a page of the standards matching the filter. Pass the previous
// page's NextCursor as cursor for the next page.
func (a *Alerts) StandardsSearchWithContext(
	ctx context.Context,
	accountID int,
	filter AlertsStandardFilterInput,
	cursor *string,
	first *int,
) (*AlertsStandardsSearchResultSet, error) {
	resp := standardsSearchResponse{}
	vars := map[string]interface{}{
		"accountId": accountID,
		"filter":    filter,
		"cursor":    cursor,
		"first":     first,
	}

	if err := a.NerdGraphQueryWithContext(ctx, standardsSearchQuery, vars, &resp); err != nil {
		return nil, err
	}

	return resp.Actor.Account.Alerts.StandardsSearch, nil
}

// CreateConditionFromTemplate requests an alert condition created from a template. The condition is
// created asynchronously: poll GetConditionRequest with the returned RequestID until its status is no
// longer IN_PROGRESS.
func (a *Alerts) CreateConditionFromTemplate(
	accountID int,
	policyID string,
	template AlertsConditionTemplateReferenceInput,
	condition AlertsConditionInput,
) (*AlertsConditionRequest, error) {
	return a.CreateConditionFromTemplateWithContext(context.Background(), accountID, policyID, template, condition)
}

// CreateConditionFromTemplateWithContext requests an alert condition created from a template. The
// condition is created asynchronously: poll GetConditionRequestWithContext with the returned RequestID
// until its status is no longer IN_PROGRESS.
func (a *Alerts) CreateConditionFromTemplateWithContext(
	ctx context.Context,
	accountID int,
	policyID string,
	template AlertsConditionTemplateReferenceInput,
	condition AlertsConditionInput,
) (*AlertsConditionRequest, error) {
	resp := conditionCreateResponse{}
	vars := map[string]interface{}{
		"accountId": accountID,
		"policyId":  policyID,
		"template":  template,
		"condition": condition,
	}

	if err := a.NerdGraphQueryWithContext(ctx, createConditionFromTemplateMutation, vars, &resp); err != nil {
		return nil, err
	}

	return resp.AlertsConditionCreate, nil
}

// GetConditionRequest returns a condition create request, or nil when none has the ID.
func (a *Alerts) GetConditionRequest(accountID int, requestID string) (*AlertsConditionRequest, error) {
	return a.GetConditionRequestWithContext(context.Background(), accountID, requestID)
}

// GetConditionRequestWithContext returns a condition create request, or nil when none has the ID.
func (a *Alerts) GetConditionRequestWithContext(
	ctx context.Context,
	accountID int,
	requestID string,
) (*AlertsConditionRequest, error) {
	resp := conditionRequestResponse{}
	vars := map[string]interface{}{
		"accountId": accountID,
		"requestId": requestID,
	}

	if err := a.NerdGraphQueryWithContext(ctx, conditionRequestQuery, vars, &resp); err != nil {
		return nil, err
	}

	return resp.Actor.Account.Alerts.ConditionRequest, nil
}

type standardsSearchResponse struct {
	Actor struct {
		Account struct {
			Alerts struct {
				StandardsSearch *AlertsStandardsSearchResultSet `json:"standardsSearch"`
			} `json:"alerts"`
		} `json:"account"`
	} `json:"actor"`
}

type conditionCreateResponse struct {
	AlertsConditionCreate *AlertsConditionRequest `json:"alertsConditionCreate"`
}

type conditionRequestResponse struct {
	Actor struct {
		Account struct {
			Alerts struct {
				ConditionRequest *AlertsConditionRequest `json:"conditionRequest"`
			} `json:"alerts"`
		} `json:"account"`
	} `json:"actor"`
}

const (
	graphqlConditionTemplateFields = `
		id
		key
		version
		name
	`

	standardsSearchQuery = `
		query($accountId: Int!, $filter: AlertsStandardFilterInput, $cursor: String, $first: Int) {
			actor { account(id: $accountId) { alerts {
				standardsSearch(cursor: $cursor, filter: $filter, first: $first) {
					totalCount
					nextCursor
					items {
						id
						key
						entityDomainType { domain type }
						name
						conditionTemplates {` +
		graphqlConditionTemplateFields +
		`} } } } } } }`

	createConditionFromTemplateMutation = `
		mutation(
			$accountId: Int!,
			$policyId: ID!,
			$template: AlertsConditionTemplateReferenceInput!,
			$condition: AlertsConditionInput!
		) {
			alertsConditionCreate(accountId: $accountId, policyId: $policyId, template: $template, condition: $condition) {
				requestId
			}
		}`

	conditionRequestQuery = `
		query($accountId: Int!, $requestId: ID!) {
			actor { account(id: $accountId) { alerts {
				conditionRequest(requestId: $requestId) {
					requestId
					status
					... on AlertsSucceededConditionRequest { conditionId }
					... on AlertsFailedConditionRequest { error { code message } }
				}
			} } }
		}`
)
