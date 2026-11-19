//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

func TestAuditLogRecordsAuthenticationAndWrites(t *testing.T) {
	server := qa.NewTestServer(t)
	owner := server.CreateUser(t, "owner")
	session := server.Login(t, owner.User.Email, owner.Password)

	created := server.Request(t, http.MethodPost, "/api/v1/monitor-groups", map[string]string{
		"name": "Audit group",
	}, session.CSRFToken)
	require.Equal(t, http.StatusCreated, created.Status, string(created.Body))

	logs := server.Request(t, http.MethodGet, "/api/v1/audit-logs?limit=50", nil, "")
	require.Equal(t, http.StatusOK, logs.Status, string(logs.Body))

	var payload struct {
		Items []struct {
			Action       string  `json:"action"`
			ResourceType string  `json:"resource_type"`
			ActorUserID  *string `json:"actor_user_id"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(logs.Body, &payload))
	require.NotEmpty(t, payload.Items)

	actions := make(map[string]bool, len(payload.Items))
	for _, entry := range payload.Items {
		actions[entry.Action] = true
		if entry.Action == "auth.login.success" {
			assert.Equal(t, "user", entry.ResourceType)
			require.NotNil(t, entry.ActorUserID)
			assert.Equal(t, owner.User.ID.String(), *entry.ActorUserID)
		}
	}
	assert.True(t, actions["auth.login.success"], "successful login must be audited")
	assert.True(t, actions["group.created"], "group creation must be audited")
}
