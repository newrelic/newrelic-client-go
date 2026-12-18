package aimonitoring

import "encoding/json"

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
