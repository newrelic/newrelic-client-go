//go:build integration
// +build integration

// Package-level coverage note
//
// These integration tests use a dedicated fleet account (NEW_RELIC_FLEET_TEST_*)
// and are organised into four focused workflows:
//
//  1. Fleet lifecycle  – create, update, read, search, delete a fleet.
//  2. Configuration lifecycle – create a config, add versions, read by version,
//     list all versions, delete a version, delete the config.
//  3. Deployment & managed-entity search – read-only searches only.
//  4. Fleet traits – create fleets with each agent control mode, read the
//     traits back, and check that the API rejects invalid combinations.
//
// What is intentionally NOT covered and why:
//
//   - Adding/removing managed entities (fleet members): a managed entity is a
//     host that has the NR Infrastructure agent installed and actively reporting
//     to the fleet account. There is no programmatic way to enrol a host from a
//     test — it requires a real agent to be running and assigned to the fleet.
//     Hardcoding entity GUIDs from real hosts is fragile because those hosts
//     eventually stop reporting and the GUIDs become stale.
//
//   - Creating or updating fleet deployments: a deployment targets a fleet that
//     has at least one managed entity enrolled in a ring. Without controllable
//     managed entities (see above) any create/update call will fail with
//     "Error occurred while adding managed entities to the fleet ring". The
//     deployment APIs are therefore only exercised via read-only entity search.
//
//   - Triggering a deployment (FleetControlDeploy): depends on a valid
//     deployment in a non-terminal phase, which in turn requires managed
//     entities. Out of scope for the same reason.

package fleetcontrol

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	mock "github.com/newrelic/newrelic-client-go/v2/pkg/testhelpers"
)

// TestIntegrationFleetLifecycle covers the full fleet CRUD flow plus entity
// lookup operations (GetEntity, GetEntitySearch) that are driven by the fleet
// created within the same test — no hardcoded GUIDs.
func TestIntegrationFleetLifecycle(t *testing.T) {
	t.Parallel()

	_, err := mock.GetFleetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	client := newIntegrationTestClient(t)

	// --- Create ---
	fleetName := fmt.Sprintf("integration-test-fleet-%d", time.Now().Unix())
	createInput := FleetControlFleetEntityCreateInput{
		Name:              fleetName,
		Description:       "Fleet created by integration test",
		ManagedEntityType: FleetControlManagedEntityTypeTypes.HOST,
		Product:           "Infrastructure",
		Scope: FleetControlScopedReferenceInput{
			ID:   testOrganizationID,
			Type: FleetControlEntityScopeTypes.ORGANIZATION,
		},
		OperatingSystem: &FleetControlOperatingSystemCreateInput{
			Type: FleetControlOperatingSystemTypeTypes.LINUX,
		},
		Tags: []FleetControlTagInput{
			{Key: "environment", Values: []string{"test"}},
		},
	}

	var fleetID string
	deleted := false
	defer func() {
		if deleted || fleetID == "" {
			return
		}
		_, _ = client.FleetControlDeleteFleet(fleetID) // best-effort cleanup
	}()

	createResp, err := client.FleetControlCreateFleet(createInput)
	require.NoError(t, err)
	require.NotNil(t, createResp)
	require.NotEmpty(t, createResp.Entity.ID)
	require.Equal(t, fleetName, createResp.Entity.Name)

	fleetID = createResp.Entity.ID

	// --- Update ---
	updatedName := fmt.Sprintf("integration-test-fleet-updated-%d", time.Now().Unix())
	updateResp, err := client.FleetControlUpdateFleet(FleetControlUpdateFleetEntityInput{
		Name:        updatedName,
		Description: "Updated by integration test",
		Tags: []FleetControlTagInput{
			{Key: "environment", Values: []string{"test"}},
			{Key: "updated", Values: []string{"true"}},
		},
	}, fleetID)
	require.NoError(t, err)
	require.NotNil(t, updateResp)
	require.Equal(t, fleetID, updateResp.Entity.ID)
	require.Equal(t, updatedName, updateResp.Entity.Name)

	// --- GetEntity (by ID from create response — no hardcoded GUID) ---
	entity, err := client.GetEntity(fleetID)
	require.NoError(t, err)
	require.NotNil(t, entity)

	fleetEntity, ok := (*entity).(*EntityManagementFleetEntity)
	require.True(t, ok, "expected *EntityManagementFleetEntity")
	require.Equal(t, fleetID, fleetEntity.ID)
	require.Equal(t, updatedName, fleetEntity.Name)
	require.Equal(t, "FLEET", fleetEntity.Type)

	// --- GetEntitySearch (search for FLEET entities, verify ours is present) ---
	searchResp, err := client.GetEntitySearch(nil, "type = 'FLEET'")
	require.NoError(t, err)
	require.NotNil(t, searchResp)
	require.GreaterOrEqual(t, len(searchResp.Entities), 1, "expected at least the fleet we created")

	found := false
	for _, e := range searchResp.Entities {
		if fe, ok := e.(*EntityManagementFleetEntity); ok && fe.ID == fleetID {
			found = true
			require.Equal(t, "FLEET", fe.Type)
		}
	}
	require.True(t, found, "created fleet not found in entity search results")

	// --- Delete ---
	deleteResp, err := client.FleetControlDeleteFleet(fleetID)
	require.NoError(t, err)
	require.NotNil(t, deleteResp)
	require.Equal(t, fleetID, deleteResp.ID)
	deleted = true
}

// TestIntegrationConfigurationLifecycle covers the full configuration CRUD
// flow: create config (v1), add a second version (v2), get each version by
// config entity GUID, get all versions, delete v1, then delete the config.
// Everything is driven by GUIDs returned from the API — no hardcoded values.
func TestIntegrationConfigurationLifecycle(t *testing.T) {
	t.Parallel()

	_, err := mock.GetFleetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	client := newIntegrationTestClient(t)

	const (
		bodyV1 = "Body for Version 1"
		bodyV2 = "Body for Version 2"
	)

	var configGUID, v1GUID string
	configDeleted := false
	defer func() {
		if configDeleted || configGUID == "" {
			return
		}
		_, _ = client.FleetControlDeleteConfiguration(configGUID, testOrganizationID) // best-effort cleanup
	}()

	// --- Create config (v1) ---
	createV1Resp, err := client.FleetControlCreateConfiguration(
		bodyV1,
		map[string]interface{}{
			"x-newrelic-client-go-custom-headers": map[string]string{
				"Newrelic-Entity": `{"name": "integration-test-config", "agentType": "NRInfra", "managedEntityType": "KUBERNETESCLUSTER"}`,
			},
		},
		testOrganizationID,
	)
	require.NoError(t, err)
	require.NotEmpty(t, createV1Resp.ConfigurationEntityGUID)
	require.NotEmpty(t, createV1Resp.ConfigurationVersion.ConfigurationVersionEntityGUID)
	require.Equal(t, 1, createV1Resp.ConfigurationVersion.ConfigurationVersionNumber)

	configGUID = createV1Resp.ConfigurationEntityGUID
	v1GUID = createV1Resp.ConfigurationVersion.ConfigurationVersionEntityGUID

	// --- Add version (v2) ---
	createV2Resp, err := client.FleetControlCreateConfiguration(
		bodyV2,
		map[string]interface{}{
			"x-newrelic-client-go-custom-headers": map[string]string{
				"Newrelic-Entity": fmt.Sprintf(`{"agentConfiguration": "%s"}`, configGUID),
			},
		},
		testOrganizationID,
	)
	require.NoError(t, err)
	require.NotEmpty(t, createV2Resp.ConfigurationEntityGUID)
	require.NotEmpty(t, createV2Resp.ConfigurationVersion.ConfigurationVersionEntityGUID)
	require.Equal(t, 2, createV2Resp.ConfigurationVersion.ConfigurationVersionNumber)
	require.NotEqual(t, v1GUID, createV2Resp.ConfigurationVersion.ConfigurationVersionEntityGUID)

	v2GUID := createV2Resp.ConfigurationVersion.ConfigurationVersionEntityGUID

	// Give the blob service a moment to index the new versions
	time.Sleep(5 * time.Second)

	// The blob service stores the POST body as-is. Since PostWithContext JSON-marshals
	// its argument, a plain Go string is stored with outer quotes (e.g. `"Body for Version 2"`).
	// We strip those quotes when asserting to compare against the original content.
	configBody := func(r *GetConfigurationResponse) string {
		return strings.Trim(string(*r), "\"")
	}

	// --- Get latest (should be v2) ---
	latestResp, err := client.FleetControlGetConfiguration(
		configGUID, testOrganizationID, GetConfigurationModeTypes.ConfigEntity, -1,
	)
	require.NoError(t, err)
	require.Equal(t, bodyV2, configBody(latestResp))

	// --- Get v1 by version number ---
	v1Resp, err := client.FleetControlGetConfiguration(
		configGUID, testOrganizationID, GetConfigurationModeTypes.ConfigEntity, 1,
	)
	require.NoError(t, err)
	require.Equal(t, bodyV1, configBody(v1Resp))

	// --- Get v2 directly via version entity GUID ---
	v2Resp, err := client.FleetControlGetConfiguration(
		v2GUID, testOrganizationID, GetConfigurationModeTypes.ConfigVersionEntity, -1,
	)
	require.NoError(t, err)
	require.Equal(t, bodyV2, configBody(v2Resp))

	// --- List all versions ---
	versionsResp, err := client.FleetControlGetConfigurationVersions(configGUID, testOrganizationID)
	require.NoError(t, err)
	require.NotNil(t, versionsResp)
	require.GreaterOrEqual(t, len(versionsResp.Versions), 2)

	foundV1, foundV2 := false, false
	for _, v := range versionsResp.Versions {
		if v.Version == "1" {
			foundV1 = true
		}
		if v.Version == "2" {
			foundV2 = true
		}
	}
	require.True(t, foundV1, "expected version 1 in list")
	require.True(t, foundV2, "expected version 2 in list")

	// --- Delete v1 (version-level delete) ---
	err = client.FleetControlDeleteConfigurationVersion(v1GUID, testOrganizationID)
	require.NoError(t, err)

	// --- Delete the config entirely ---
	_, err = client.FleetControlDeleteConfiguration(configGUID, testOrganizationID)
	require.NoError(t, err)
	configDeleted = true
}

// TestIntegrationDeploymentAndManagedEntitySearch exercises the search/read APIs
// for fleet deployments and managed (host) entities.
//
// Create/update operations for both deployments and managed-entity membership
// are deliberately excluded here — see the package-level note at the top of
// this file for the full rationale. In short: both require a real NR
// Infrastructure agent to be running and enrolled in the fleet, which cannot
// be orchestrated from an integration test.
func TestIntegrationDeploymentAndManagedEntitySearch(t *testing.T) {
	t.Parallel()

	_, err := mock.GetFleetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	client := newIntegrationTestClient(t)

	// Search for any fleet deployment entities in the org
	deploymentSearch, err := client.GetEntitySearch(nil, "type = 'FLEET_DEPLOYMENT'")
	require.NoError(t, err)
	require.NotNil(t, deploymentSearch)
	// Zero results is acceptable in a fresh account — we just verify the call works
	for _, e := range deploymentSearch.Entities {
		dep, ok := e.(*EntityManagementFleetDeploymentEntity)
		require.True(t, ok, "expected *EntityManagementFleetDeploymentEntity for FLEET_DEPLOYMENT result")
		require.NotEmpty(t, dep.ID)
	}

	// Search for any existing fleet entities (read-only sanity check)
	fleetSearch, err := client.GetEntitySearch(nil, "type = 'FLEET'")
	require.NoError(t, err)
	require.NotNil(t, fleetSearch)
	for _, e := range fleetSearch.Entities {
		fe, ok := e.(*EntityManagementFleetEntity)
		require.True(t, ok, "expected *EntityManagementFleetEntity for FLEET result")
		require.NotEmpty(t, fe.ID)
		require.Equal(t, "FLEET", fe.Type)
	}

	// If any fleets exist, verify GetFleetMembers works (cursor=nil means first page)
	if len(fleetSearch.Entities) > 0 {
		firstFleet := fleetSearch.Entities[0].(*EntityManagementFleetEntity)
		membersResp, err := client.GetFleetMembers(nil, &FleetControlFleetMembersFilterInput{
			FleetId: firstFleet.ID,
		})
		require.NoError(t, err)
		require.NotNil(t, membersResp)
		// Zero members is fine; we just confirm the API round-trips cleanly
	}
}

// TestIntegrationFleetTraitsFullManagement creates a HOST fleet with the
// FULL_MANAGEMENT mode and no products. Traits can't change after create, so
// the update must keep them.
func TestIntegrationFleetTraitsFullManagement(t *testing.T) {
	t.Parallel()

	_, err := mock.GetFleetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	client := newIntegrationTestClient(t)

	fleetName := fmt.Sprintf("integration-test-fleet-traits-full-%d", time.Now().UnixNano())
	createResp, err := client.FleetControlCreateFleet(FleetControlFleetEntityCreateInput{
		Name:              fleetName,
		ManagedEntityType: FleetControlManagedEntityTypeTypes.HOST,
		Scope: FleetControlScopedReferenceInput{
			ID:   testOrganizationID,
			Type: FleetControlEntityScopeTypes.ORGANIZATION,
		},
		OperatingSystem: &FleetControlOperatingSystemCreateInput{
			Type: FleetControlOperatingSystemTypeTypes.LINUX,
		},
		Traits: &FleetControlFleetTraitsCreateInput{
			AgentControlMode: FleetControlFleetAgentControlModeTypes.FULL_MANAGEMENT,
		},
	})
	require.NoError(t, err)
	require.NotNil(t, createResp)
	fleetID := createResp.Entity.ID
	require.NotEmpty(t, fleetID)
	defer func() { _, _ = client.FleetControlDeleteFleet(fleetID) }() // best-effort cleanup

	require.Equal(t, FleetControlFleetAgentControlModeTypes.FULL_MANAGEMENT, createResp.Entity.Traits.AgentControlMode)
	require.Empty(t, createResp.Entity.Traits.Products)

	updateResp, err := client.FleetControlUpdateFleet(FleetControlUpdateFleetEntityInput{
		Name: fleetName + "-updated",
	}, fleetID)
	require.NoError(t, err)
	require.NotNil(t, updateResp)
	require.Equal(t, FleetControlFleetAgentControlModeTypes.FULL_MANAGEMENT, updateResp.Entity.Traits.AgentControlMode)
	require.Empty(t, updateResp.Entity.Traits.Products)

	fleetEntity := getFleetEntity(t, client, fleetID)
	require.Equal(t, EntityManagementFleetAgentControlModeTypes.FULL_MANAGEMENT, fleetEntity.Traits.AgentControlMode)
	require.Empty(t, fleetEntity.Traits.Products)
}

// TestIntegrationFleetTraitsConfigAgentsOnly creates a KUBERNETESCLUSTER fleet
// with the CONFIG_AGENTS_ONLY mode and the PIPELINE_CONTROL_GATEWAY product,
// then reads the traits back through GetEntity and GetEntitySearch.
func TestIntegrationFleetTraitsConfigAgentsOnly(t *testing.T) {
	t.Parallel()

	_, err := mock.GetFleetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	client := newIntegrationTestClient(t)

	fleetName := fmt.Sprintf("integration-test-fleet-traits-config-%d", time.Now().UnixNano())
	createResp, err := client.FleetControlCreateFleet(FleetControlFleetEntityCreateInput{
		Name:              fleetName,
		ManagedEntityType: FleetControlManagedEntityTypeTypes.KUBERNETESCLUSTER,
		Scope: FleetControlScopedReferenceInput{
			ID:   testOrganizationID,
			Type: FleetControlEntityScopeTypes.ORGANIZATION,
		},
		Traits: &FleetControlFleetTraitsCreateInput{
			AgentControlMode: FleetControlFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY,
			Products:         []FleetControlFleetProduct{FleetControlFleetProductTypes.PIPELINE_CONTROL_GATEWAY},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, createResp)
	fleetID := createResp.Entity.ID
	require.NotEmpty(t, fleetID)
	defer func() { _, _ = client.FleetControlDeleteFleet(fleetID) }() // best-effort cleanup

	require.Equal(t, FleetControlFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY, createResp.Entity.Traits.AgentControlMode)
	require.Equal(t, []FleetControlFleetProduct{FleetControlFleetProductTypes.PIPELINE_CONTROL_GATEWAY}, createResp.Entity.Traits.Products)

	wantMode := EntityManagementFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY
	wantProducts := []EntityManagementFleetProduct{EntityManagementFleetProductTypes.PIPELINE_CONTROL_GATEWAY}

	fleetEntity := getFleetEntity(t, client, fleetID)
	require.Equal(t, wantMode, fleetEntity.Traits.AgentControlMode)
	require.Equal(t, wantProducts, fleetEntity.Traits.Products)

	searched := findFleetInSearch(t, client, fleetID)
	require.Equal(t, wantMode, searched.Traits.AgentControlMode)
	require.Equal(t, wantProducts, searched.Traits.Products)
}

// findFleetInSearch pages through the FLEET entity search until it finds
// fleetID. The search accepts only a type filter, so it can't filter by ID.
func findFleetInSearch(t *testing.T, client Fleetcontrol, fleetID string) *EntityManagementFleetEntity {
	t.Helper()

	var cursor *string
	for page := 0; page < 50; page++ {
		searchResp, err := client.GetEntitySearch(cursor, "type = 'FLEET'")
		require.NoError(t, err)
		require.NotNil(t, searchResp)
		for _, e := range searchResp.Entities {
			if fe, ok := e.(*EntityManagementFleetEntity); ok && fe.ID == fleetID {
				return fe
			}
		}
		if searchResp.NextCursor == "" {
			break
		}
		next := searchResp.NextCursor
		cursor = &next
	}
	require.Failf(t, "fleet not found", "fleet %s not found in entity search results", fleetID)
	return nil
}

// TestIntegrationFleetTraitsInvalid checks that the API rejects trait
// combinations it does not allow.
func TestIntegrationFleetTraitsInvalid(t *testing.T) {
	t.Parallel()

	_, err := mock.GetFleetTestAccountID()
	if err != nil {
		t.Skipf("%s", err)
	}

	client := newIntegrationTestClient(t)

	cases := []struct {
		name              string
		managedEntityType FleetControlManagedEntityType
		operatingSystem   *FleetControlOperatingSystemCreateInput
		products          []FleetControlFleetProduct
		wantErr           string
	}{
		{
			name:              "config agents only on a host fleet",
			managedEntityType: FleetControlManagedEntityTypeTypes.HOST,
			operatingSystem:   &FleetControlOperatingSystemCreateInput{Type: FleetControlOperatingSystemTypeTypes.LINUX},
			products:          []FleetControlFleetProduct{FleetControlFleetProductTypes.PIPELINE_CONTROL_GATEWAY},
			wantErr:           "KUBERNETESCLUSTER",
		},
		{
			name:              "config agents only without the PCG product",
			managedEntityType: FleetControlManagedEntityTypeTypes.KUBERNETESCLUSTER,
			wantErr:           "PIPELINE_CONTROL_GATEWAY",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := client.FleetControlCreateFleet(FleetControlFleetEntityCreateInput{
				Name:              fmt.Sprintf("integration-test-fleet-traits-invalid-%d", time.Now().UnixNano()),
				ManagedEntityType: tc.managedEntityType,
				OperatingSystem:   tc.operatingSystem,
				Scope: FleetControlScopedReferenceInput{
					ID:   testOrganizationID,
					Type: FleetControlEntityScopeTypes.ORGANIZATION,
				},
				Traits: &FleetControlFleetTraitsCreateInput{
					AgentControlMode: FleetControlFleetAgentControlModeTypes.CONFIG_AGENTS_ONLY,
					Products:         tc.products,
				},
			})
			if resp != nil && resp.Entity.ID != "" {
				_, _ = client.FleetControlDeleteFleet(resp.Entity.ID) // best-effort cleanup
			}
			require.Error(t, err)
			require.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

func getFleetEntity(t *testing.T, client Fleetcontrol, fleetID string) *EntityManagementFleetEntity {
	t.Helper()

	entity, err := client.GetEntity(fleetID)
	require.NoError(t, err)
	require.NotNil(t, entity)

	fleetEntity, ok := (*entity).(*EntityManagementFleetEntity)
	require.True(t, ok, "expected *EntityManagementFleetEntity")
	require.Equal(t, fleetID, fleetEntity.ID)
	return fleetEntity
}
