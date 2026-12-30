package webhook

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWebhookConfigMask(t *testing.T) {
	cfg := &WebhookConfig{
		ID:          "wh-1",
		Name:        "test",
		SigningKey:  "UATPROD-FEISHU-SECRET-0123456789",
		AccessToken: "access-token-secret-0123456789",
		AuthValue:   "auth-secret-value",
	}
	masked := cfg.Mask()
	raw, err := json.Marshal(masked)
	require.NoError(t, err)
	body := string(raw)

	require.NotContains(t, body, cfg.SigningKey)
	require.NotContains(t, body, cfg.AccessToken)
	require.NotContains(t, body, cfg.AuthValue)
	require.Contains(t, body, "UAT***789")
	require.Contains(t, body, "acc***789")
	require.Contains(t, body, `"auth_value":"***"`)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	require.Equal(t, "UAT***789", decoded["signing_key"])
	require.Equal(t, "acc***789", decoded["access_token"])
	require.Equal(t, "***", decoded["auth_value"])
}

func TestWebhookConfigMaskShortAndEmptySecrets(t *testing.T) {
	cfg := &WebhookConfig{SigningKey: "short", AccessToken: "123456"}
	raw, err := json.Marshal(cfg.Mask())
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	require.Equal(t, "***", decoded["signing_key"])
	require.Equal(t, "***", decoded["access_token"])
	require.Equal(t, "", decoded["auth_value"])

	empty := &WebhookConfig{}
	raw, err = json.Marshal(empty.Mask())
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &decoded))
	require.Equal(t, "", decoded["signing_key"])
	require.Equal(t, "", decoded["access_token"])
	require.Equal(t, "", decoded["auth_value"])
}
