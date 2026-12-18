package aimonitoring

import (
	"context"
	"encoding/json"
)

// DO NOT DELETE
//
// This file holds code that tutone cannot generate correctly for this package.
// Regenerating pkg/aimonitoring should leave this file intact.

// AimDatasetInsertRecordInput - Records to insert into a dataset at a specific position.
//
// Hand-written (skip_type_create in .tutone.yml): AfterId is a pointer because 0 (prepend)
// and omitted (append) mean different things, which `int,omitempty` cannot express.
type AimDatasetInsertRecordInput struct {
	// The identifier of the record after which the new records will be inserted.
	// Use 0 to prepend to the beginning of the dataset.
	// Omit or pass null to append to the end of the dataset.
	AfterId *int `json:"afterId,omitempty"`
	// The records to insert.
	Records []AimDatasetRecordInput `json:"records"`
}

type EntityManagementAiProviderConfigEntity struct {
	AdditionalParams []EntityManagementAdditionalParameter `json:"additionalParams,omitempty"`
	Description      string                                `json:"description,omitempty"`
	Enabled          *bool                                 `json:"enabled,omitempty"`
	ID               string                                `json:"id"`
	Metadata         EntityManagementMetadata              `json:"metadata"`
	Name             string                                `json:"name"`
	Scope            EntityManagementScopedReference       `json:"scope"`
	Tags             []EntityManagementTag                 `json:"tags"`
	Type             string                                `json:"type"`
}

func (x *EntityManagementAiProviderConfigEntity) ImplementsEntityManagementEntity() {}

// UnmarshalJSON decodes the single `entity` of an entityManagement result.
//
// Hand-written: the generator did not emit it for this package, although it has an interface-typed field
// (the same function is generated in the fleetcontrol and pipelinecontrol packages). Without it, GetEntity
// fails with "cannot unmarshal object into ... EntityManagementEntityInterface". If a future generation
// emits it, delete this one.
func (x *EntityManagementActorStitchedFields) UnmarshalJSON(b []byte) error {
	var objMap map[string]*json.RawMessage

	if err := json.Unmarshal(b, &objMap); err != nil {
		return err
	}

	for k, v := range objMap {
		if v == nil {
			continue
		}

		switch k {
		case "entity":
			entity, err := UnmarshalEntityManagementEntityInterface(*v)
			if err != nil {
				return err
			}

			if entity != nil {
				x.Entity = *entity
			}
		case "entitySearch":
			if err := json.Unmarshal(*v, &x.EntitySearch); err != nil {
				return err
			}
		}
	}

	return nil
}

// AiPlaygroundEntity is an AI_PLAYGROUND entity: the playground of a user in an account.
//
// Hand-written, like the search below. EntityManagementAiPlaygroundEntity is not generated into the shared
// entity queries (it is not listed under include_implementations in .tutone.yml): its latestVersionId is
// nullable there and non-null on the dataset entities, and NerdGraph rejects a query that selects both with
// FieldsConflict, which would break every other entity query of this package.
type AiPlaygroundEntity struct {
	// The entity's global unique identifier.
	ID string `json:"id"`
	// The playground's name; the playground page names it "<user id>:<account id>:defaultconfig".
	Name string `json:"name"`
	// The entity's scope.
	Scope EntityManagementScopedReference `json:"scope"`
}

// AiPlaygroundEntitySearchResult is one page of AI_PLAYGROUND entities.
type AiPlaygroundEntitySearchResult struct {
	// The playgrounds of this page.
	Entities []AiPlaygroundEntity `json:"entities"`
	// The cursor of the next page, empty on the last one.
	NextCursor string `json:"nextCursor,omitempty"`
}

type aiPlaygroundEntitySearchResponse struct {
	Actor struct {
		EntityManagement struct {
			EntitySearch AiPlaygroundEntitySearchResult `json:"entitySearch"`
		} `json:"entityManagement"`
	} `json:"actor"`
}

// GetAiPlaygroundEntitySearch reads one page of the AI_PLAYGROUND entities the API key can see. Pass a nil cursor
// for the first page and the NextCursor of the previous page for the next one.
func (a *Aimonitoring) GetAiPlaygroundEntitySearch(cursor *string) (*AiPlaygroundEntitySearchResult, error) {
	return a.GetAiPlaygroundEntitySearchWithContext(context.Background(), cursor)
}

// GetAiPlaygroundEntitySearchWithContext is GetAiPlaygroundEntitySearch with a context.
func (a *Aimonitoring) GetAiPlaygroundEntitySearchWithContext(ctx context.Context, cursor *string) (*AiPlaygroundEntitySearchResult, error) {
	resp := aiPlaygroundEntitySearchResponse{}
	vars := map[string]interface{}{
		"cursor": cursor,
	}

	if err := a.client.NerdGraphQueryWithContext(ctx, getAiPlaygroundEntitySearchQuery, vars, &resp); err != nil {
		return nil, err
	}

	return &resp.Actor.EntityManagement.EntitySearch, nil
}

// Its own query, never merged with the generated ones: see AiPlaygroundEntity.
const getAiPlaygroundEntitySearchQuery = `query(
	$cursor: String,
) { actor { entityManagement { entitySearch(
	query: "type = 'AI_PLAYGROUND'",
	cursor: $cursor,
) {
	entities {
		id
		name
		... on EntityManagementAiPlaygroundEntity {
			scope {
				id
				type
			}
		}
	}
	nextCursor
} } } }`
