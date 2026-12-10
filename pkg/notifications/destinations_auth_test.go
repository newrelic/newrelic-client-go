//go:build unit
// +build unit

package notifications

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mock "github.com/newrelic/newrelic-client-go/v2/pkg/testhelpers"
)

// Only the credentials object matching the chosen auth type may be serialized;
// the others must be omitted (null), not sent as empty objects.
func TestAiNotificationsCredentialsInput_OnlyChosenAuthSerialized(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		auth    AiNotificationsCredentialsInput
		present string
		absent  []string
	}{
		"basic": {
			auth: AiNotificationsCredentialsInput{
				Type:  AiNotificationsAuthTypeTypes.BASIC,
				Basic: &AiNotificationsBasicAuthInput{User: "u", Password: "p"},
			},
			present: "basic",
			absent:  []string{"token", "oauth2", "customHeaders"},
		},
		"token": {
			auth: AiNotificationsCredentialsInput{
				Type:  AiNotificationsAuthTypeTypes.TOKEN,
				Token: &AiNotificationsTokenAuthInput{Prefix: "Bearer", Token: "t"},
			},
			present: "token",
			absent:  []string{"basic", "oauth2", "customHeaders"},
		},
		"custom headers": {
			auth: AiNotificationsCredentialsInput{
				Type: AiNotificationsAuthTypeTypes.CUSTOM_HEADERS,
				CustomHeaders: &AiNotificationsCustomHeadersAuthInput{
					CustomHeaders: []AiNotificationsCustomHeaderInput{{Key: "X-Api-Key", Value: "v"}},
				},
			},
			present: "customHeaders",
			absent:  []string{"basic", "token", "oauth2"},
		},
		"oauth2 client credentials": {
			auth: AiNotificationsCredentialsInput{
				Type: AiNotificationsAuthTypeTypes.OAUTH2,
				Oauth2: &AiNotificationsOAuth2AuthInput{
					GrantType:      AiNotificationsOAuth2GrantTypeTypes.CLIENT_CREDENTIALS,
					AccessTokenURL: "https://auth.example.com/oauth/token",
					ClientId:       "id",
					ClientSecret:   "secret",
				},
			},
			present: "oauth2",
			absent:  []string{"basic", "token", "customHeaders"},
		},
		"oauth2 authorization code": {
			auth: AiNotificationsCredentialsInput{
				Type: AiNotificationsAuthTypeTypes.OAUTH2,
				Oauth2: &AiNotificationsOAuth2AuthInput{
					GrantType:        AiNotificationsOAuth2GrantTypeTypes.AUTHORIZATION_CODE,
					AccessTokenURL:   "https://auth.example.com/oauth/token",
					AuthorizationURL: "https://auth.example.com/oauth/authorize",
					ClientId:         "id",
					ClientSecret:     "secret",
				},
			},
			present: "oauth2",
			absent:  []string{"basic", "token", "customHeaders"},
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			raw, err := json.Marshal(tc.auth)
			require.NoError(t, err)

			var got map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(raw, &got))

			assert.Contains(t, got, tc.present)
			assert.Contains(t, got, "type")
			for _, key := range tc.absent {
				assert.NotContains(t, got, key)
			}
		})
	}
}

func TestAiNotificationsOAuth2AuthInput_Serialization(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		input    AiNotificationsOAuth2AuthInput
		expected map[string]interface{}
		omitted  []string
	}{
		"client credentials": {
			input: AiNotificationsOAuth2AuthInput{
				GrantType:      AiNotificationsOAuth2GrantTypeTypes.CLIENT_CREDENTIALS,
				AccessTokenURL: "https://auth.example.com/oauth/token",
				ClientId:       "id",
				ClientSecret:   "secret",
				Audience:       "https://api.example.com",
				Scope:          "read:alerts",
				Prefix:         "Bearer",
			},
			expected: map[string]interface{}{
				"grantType":      "CLIENT_CREDENTIALS",
				"accessTokenUrl": "https://auth.example.com/oauth/token",
				"clientId":       "id",
				"clientSecret":   "secret",
				"audience":       "https://api.example.com",
				"scope":          "read:alerts",
				"prefix":         "Bearer",
			},
			omitted: []string{"refreshToken", "refreshInterval"},
		},
		"client credentials without optional fields": {
			input: AiNotificationsOAuth2AuthInput{
				GrantType:      AiNotificationsOAuth2GrantTypeTypes.CLIENT_CREDENTIALS,
				AccessTokenURL: "https://auth.example.com/oauth/token",
				ClientId:       "id",
				ClientSecret:   "secret",
			},
			expected: map[string]interface{}{
				"grantType": "CLIENT_CREDENTIALS",
			},
			omitted: []string{"audience", "scope", "prefix", "refreshToken", "refreshInterval"},
		},
		"authorization code": {
			input: AiNotificationsOAuth2AuthInput{
				GrantType:        AiNotificationsOAuth2GrantTypeTypes.AUTHORIZATION_CODE,
				AccessTokenURL:   "https://auth.example.com/oauth/token",
				AuthorizationURL: "https://auth.example.com/oauth/authorize",
				ClientId:         "id",
				ClientSecret:     "secret",
				Token:            "access",
				RefreshToken:     "refresh",
				Refreshable:      true,
				RefreshInterval:  3600,
			},
			expected: map[string]interface{}{
				"grantType":        "AUTHORIZATION_CODE",
				"authorizationUrl": "https://auth.example.com/oauth/authorize",
				"token":            "access",
				"refreshToken":     "refresh",
				"refreshable":      true,
				"refreshInterval":  float64(3600),
			},
			omitted: []string{"audience"},
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			raw, err := json.Marshal(tc.input)
			require.NoError(t, err)

			var got map[string]interface{}
			require.NoError(t, json.Unmarshal(raw, &got))

			for key, want := range tc.expected {
				assert.Equal(t, want, got[key], key)
			}
			for _, key := range tc.omitted {
				assert.NotContains(t, got, key)
			}
		})
	}
}

func TestOAuth2GrantTypeValues(t *testing.T) {
	t.Parallel()

	assert.Equal(t, AiNotificationsOAuth2GrantType("AUTHORIZATION_CODE"), AiNotificationsOAuth2GrantTypeTypes.AUTHORIZATION_CODE)
	assert.Equal(t, AiNotificationsOAuth2GrantType("CLIENT_CREDENTIALS"), AiNotificationsOAuth2GrantTypeTypes.CLIENT_CREDENTIALS)
}

// Verifies what is sent on the wire for each auth type when creating a destination:
// only the chosen auth object is present in the GraphQL variables.
func TestCreateDestination_AuthPayloadOnTheWire(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		auth    *AiNotificationsCredentialsInput
		present string
		absent  []string
	}{
		"no auth": {
			auth: nil,
		},
		"basic": {
			auth: &AiNotificationsCredentialsInput{
				Type:  AiNotificationsAuthTypeTypes.BASIC,
				Basic: &AiNotificationsBasicAuthInput{User: "u", Password: "p"},
			},
			present: "basic",
			absent:  []string{"token", "oauth2", "customHeaders"},
		},
		"token": {
			auth: &AiNotificationsCredentialsInput{
				Type:  AiNotificationsAuthTypeTypes.TOKEN,
				Token: &AiNotificationsTokenAuthInput{Prefix: "Bearer", Token: "t"},
			},
			present: "token",
			absent:  []string{"basic", "oauth2", "customHeaders"},
		},
		"custom headers": {
			auth: &AiNotificationsCredentialsInput{
				Type: AiNotificationsAuthTypeTypes.CUSTOM_HEADERS,
				CustomHeaders: &AiNotificationsCustomHeadersAuthInput{
					CustomHeaders: []AiNotificationsCustomHeaderInput{
						{Key: "X-Api-Key", Value: "v1"},
						{Key: "X-Tenant-Id", Value: "v2"},
					},
				},
			},
			present: "customHeaders",
			absent:  []string{"basic", "token", "oauth2"},
		},
		"oauth2 client credentials": {
			auth: &AiNotificationsCredentialsInput{
				Type: AiNotificationsAuthTypeTypes.OAUTH2,
				Oauth2: &AiNotificationsOAuth2AuthInput{
					GrantType:      AiNotificationsOAuth2GrantTypeTypes.CLIENT_CREDENTIALS,
					AccessTokenURL: "https://auth.example.com/oauth/token",
					ClientId:       "id",
					ClientSecret:   "secret",
				},
			},
			present: "oauth2",
			absent:  []string{"basic", "token", "customHeaders"},
		},
		"oauth2 authorization code": {
			auth: &AiNotificationsCredentialsInput{
				Type: AiNotificationsAuthTypeTypes.OAUTH2,
				Oauth2: &AiNotificationsOAuth2AuthInput{
					GrantType:        AiNotificationsOAuth2GrantTypeTypes.AUTHORIZATION_CODE,
					AccessTokenURL:   "https://auth.example.com/oauth/token",
					AuthorizationURL: "https://auth.example.com/oauth/authorize",
					ClientId:         "id",
					ClientSecret:     "secret",
				},
			},
			present: "oauth2",
			absent:  []string{"basic", "token", "customHeaders"},
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var body []byte
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var err error
				body, err = io.ReadAll(r.Body)
				assert.NoError(t, err)

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, err = w.Write([]byte(`{ "data":` + testCreateDestinationResponseJSON + ` }`))
				assert.NoError(t, err)
			}))
			defer ts.Close()

			client := New(mock.NewTestConfig(t, ts))

			input := AiNotificationsDestinationInput{
				Type: AiNotificationsDestinationTypeTypes.WEBHOOK,
				Name: "auth-payload",
				Properties: []AiNotificationsPropertyInput{
					{Key: "url", Value: "https://example.com/webhook"},
				},
				Auth: tc.auth,
			}

			_, err := client.AiNotificationsCreateDestination(&accountId, input, nil)
			require.NoError(t, err)

			var request struct {
				Variables struct {
					Destination map[string]json.RawMessage `json:"destination"`
				} `json:"variables"`
			}
			require.NoError(t, json.Unmarshal(body, &request))
			require.Contains(t, request.Variables.Destination, "name")

			if tc.auth == nil {
				assert.NotContains(t, request.Variables.Destination, "auth")
				return
			}

			var sentAuth map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(request.Variables.Destination["auth"], &sentAuth))

			assert.Contains(t, sentAuth, "type")
			assert.Contains(t, sentAuth, tc.present)
			for _, key := range tc.absent {
				assert.NotContains(t, sentAuth, key)
			}
		})
	}
}
