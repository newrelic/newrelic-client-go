//go:build unit
// +build unit

package fleetcontrol

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testFleetTraitsMutationResponse = `{
	"data": {
		"%s": {
			"entity": {
				"id": "fleet-id",
				"name": "pcg-config-only",
				"managedEntityType": "KUBERNETESCLUSTER",
				"traits": {
					"agentControlMode": "CONFIG_AGENTS_ONLY",
					"products": ["PIPELINE_CONTROL_GATEWAY"]
				}
			}
		}
	}
}`

func mutationResponse(name string) string {
	return fmt.Sprintf(testFleetTraitsMutationResponse, name)
}

func TestUnitFleetControlCreateFleet_SendsTraits(t *testing.T) {
	t.Parallel()

	client, lastRequestBody := newMockResponseCapturingRequest(t, mutationResponse("fleetControlCreateFleet"), http.StatusOK)

	result, err := client.FleetControlCreateFleet(FleetControlFleetEntityCreateInput{
		Name:              "pcg-config-only",
		ManagedEntityType: FleetControlManagedEntityTypeTypes.KUBERNETESCLUSTER,
		Traits: &FleetControlFleetTraitsCreateInput{
			AgentControlMode: FleetControlFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY,
			Products:         []FleetControlFleetProduct{FleetControlFleetProductTypes.PIPELINE_CONTROL_GATEWAY},
		},
	})
	require.NoError(t, err)

	var reqBody graphQLRequestBody
	require.NoError(t, json.Unmarshal(*lastRequestBody, &reqBody))

	assert.Contains(t, reqBody.Query, "traits {\n\t\t\tagentControlMode\n\t\t\tproducts\n\t\t}")

	fleetEntity := reqBody.Variables["fleetEntity"].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{
		"agentControlMode": "CONFIG_AGENTS_ONLY",
		"products":         []interface{}{"PIPELINE_CONTROL_GATEWAY"},
	}, fleetEntity["traits"])

	assert.Equal(t, FleetControlFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY, result.Entity.Traits.AgentControlMode)
	assert.Equal(t, []FleetControlFleetProduct{FleetControlFleetProductTypes.PIPELINE_CONTROL_GATEWAY}, result.Entity.Traits.Products)
}

func TestUnitFleetControlCreateFleet_OmitsTraitsWhenNil(t *testing.T) {
	t.Parallel()

	client, lastRequestBody := newMockResponseCapturingRequest(t, mutationResponse("fleetControlCreateFleet"), http.StatusOK)

	_, err := client.FleetControlCreateFleet(FleetControlFleetEntityCreateInput{
		Name:              "fleet",
		ManagedEntityType: FleetControlManagedEntityTypeTypes.HOST,
	})
	require.NoError(t, err)

	var reqBody graphQLRequestBody
	require.NoError(t, json.Unmarshal(*lastRequestBody, &reqBody))

	fleetEntity := reqBody.Variables["fleetEntity"].(map[string]interface{})
	assert.NotContains(t, fleetEntity, "traits")
}

func TestUnitFleetControlCreateFleet_ModeOnlySendsNullProducts(t *testing.T) {
	t.Parallel()

	client, lastRequestBody := newMockResponseCapturingRequest(t, mutationResponse("fleetControlCreateFleet"), http.StatusOK)

	_, err := client.FleetControlCreateFleet(FleetControlFleetEntityCreateInput{
		Name:              "fleet",
		ManagedEntityType: FleetControlManagedEntityTypeTypes.KUBERNETESCLUSTER,
		Traits: &FleetControlFleetTraitsCreateInput{
			AgentControlMode: FleetControlFleetAgentControlModeTypes.FULL_MANAGEMENT,
		},
	})
	require.NoError(t, err)

	var reqBody graphQLRequestBody
	require.NoError(t, json.Unmarshal(*lastRequestBody, &reqBody))

	fleetEntity := reqBody.Variables["fleetEntity"].(map[string]interface{})
	assert.Equal(t, map[string]interface{}{"agentControlMode": "FULL_MANAGEMENT", "products": nil}, fleetEntity["traits"])
}

func TestUnitFleetControlUpdateFleet_ReturnsTraits(t *testing.T) {
	t.Parallel()

	client, lastRequestBody := newMockResponseCapturingRequest(t, mutationResponse("fleetControlUpdateFleet"), http.StatusOK)

	result, err := client.FleetControlUpdateFleet(FleetControlUpdateFleetEntityInput{Name: "renamed"}, "fleet-id")
	require.NoError(t, err)

	var reqBody graphQLRequestBody
	require.NoError(t, json.Unmarshal(*lastRequestBody, &reqBody))

	assert.Contains(t, reqBody.Query, "traits {\n\t\t\tagentControlMode\n\t\t\tproducts\n\t\t}")
	assert.Equal(t, FleetControlFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY, result.Entity.Traits.AgentControlMode)
}

const testGetFleetEntityResponse = `{
	"data": {
		"actor": {
			"entityManagement": {
				"entity": {
					"__typename": "EntityManagementFleetEntity",
					"id": "fleet-id",
					"name": "pcg-config-only",
					"type": "FLEET",
					"product": ["PCG"],
					"traits": {
						"agentControlMode": "CONFIG_AGENTS_ONLY",
						"products": ["PIPELINE_CONTROL_GATEWAY"]
					}
				}
			}
		}
	}
}`

func TestUnitGetEntity_ReadsFleetTraits(t *testing.T) {
	t.Parallel()

	client, lastRequestBody := newMockResponseCapturingRequest(t, testGetFleetEntityResponse, http.StatusOK)

	result, err := client.GetEntity("fleet-id")
	require.NoError(t, err)

	var reqBody graphQLRequestBody
	require.NoError(t, json.Unmarshal(*lastRequestBody, &reqBody))
	assert.Contains(t, reqBody.Query, "traits {\n\t\t\tagentControlMode\n\t\t\tproducts\n\t\t}")

	fleet, ok := (*result).(*EntityManagementFleetEntity)
	require.True(t, ok)
	assert.Equal(t, EntityManagementFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY, fleet.Traits.AgentControlMode)
	assert.Equal(t, []EntityManagementFleetProduct{EntityManagementFleetProductTypes.PIPELINE_CONTROL_GATEWAY}, fleet.Traits.Products)
}

func TestUnitGetEntity_FleetWithoutTraits(t *testing.T) {
	t.Parallel()

	response := `{"data": {"actor": {"entityManagement": {"entity": {
		"__typename": "EntityManagementFleetEntity",
		"id": "old-fleet",
		"product": ["PCG"],
		"traits": null
	}}}}}`

	client, _ := newMockResponseCapturingRequest(t, response, http.StatusOK)

	result, err := client.GetEntity("old-fleet")
	require.NoError(t, err)

	fleet, ok := (*result).(*EntityManagementFleetEntity)
	require.True(t, ok)
	assert.Empty(t, fleet.Traits.AgentControlMode)
	assert.Nil(t, fleet.Traits.Products)
	assert.Equal(t, []string{"PCG"}, fleet.Product)
}

func TestUnitGetEntitySearch_ReadsFleetTraits(t *testing.T) {
	t.Parallel()

	response := `{"data": {"actor": {"entityManagement": {"entitySearch": {
		"entities": [{
			"__typename": "EntityManagementFleetEntity",
			"id": "fleet-id",
			"traits": {"agentControlMode": "FULL_MANAGEMENT", "products": []}
		}]
	}}}}}`

	client, lastRequestBody := newMockResponseCapturingRequest(t, response, http.StatusOK)

	result, err := client.GetEntitySearch(nil, "type = 'FLEET'")
	require.NoError(t, err)

	var reqBody graphQLRequestBody
	require.NoError(t, json.Unmarshal(*lastRequestBody, &reqBody))
	assert.Contains(t, reqBody.Query, "traits {\n\t\t\t\tagentControlMode\n\t\t\t\tproducts\n\t\t\t}")

	require.Len(t, result.Entities, 1)
	fleet, ok := result.Entities[0].(*EntityManagementFleetEntity)
	require.True(t, ok)
	assert.Equal(t, EntityManagementFleetAgentControlModeTypes.FULL_MANAGEMENT, fleet.Traits.AgentControlMode)
	assert.Empty(t, fleet.Traits.Products)
}
