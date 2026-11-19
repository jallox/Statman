//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

func TestAPIMonitorLifecycle(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(fixture.Close)

	server := qa.NewTestServer(t)
	owner := server.CreateUser(t, "owner")
	session := server.Login(t, owner.User.Email, owner.Password)

	created := server.Request(t, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name":               "QA fixture",
		"description":        "Created by the integration lifecycle test",
		"type":               "http",
		"config":             map[string]any{"url": fixture.URL, "expected_status": []int{200}},
		"interval_seconds":   60,
		"timeout_ms":         2000,
		"failure_threshold":  1,
		"recovery_threshold": 1,
		"tags":               []string{"qa", "http"},
	}, session.CSRFToken)
	require.Equal(t, http.StatusCreated, created.Status, string(created.Body))

	var monitor struct {
		ID    uuid.UUID        `json:"id"`
		Name  string           `json:"name"`
		Type  string           `json:"type"`
		Tags  []string         `json:"tags"`
		State *qa.MonitorState `json:"state"`
	}
	require.NoError(t, json.Unmarshal(created.Body, &monitor))
	require.NotEqual(t, uuid.Nil, monitor.ID)
	assert.Equal(t, "QA fixture", monitor.Name)
	assert.Equal(t, "http", monitor.Type)
	assert.Equal(t, []string{"qa", "http"}, monitor.Tags)

	detail := server.Request(t, http.MethodGet, "/api/v1/monitors/"+monitor.ID.String(), nil, "")
	require.Equal(t, http.StatusOK, detail.Status, string(detail.Body))

	checked := server.Request(t, http.MethodPost, "/api/v1/monitors/"+monitor.ID.String()+"/check", nil, session.CSRFToken)
	require.Equal(t, http.StatusOK, checked.Status, string(checked.Body))
	var result struct {
		Status    string `json:"status"`
		LatencyMS int    `json:"latency_ms"`
		MonitorID string `json:"monitor_id"`
	}
	require.NoError(t, json.Unmarshal(checked.Body, &result))
	assert.Equal(t, "up", result.Status)
	assert.Equal(t, monitor.ID.String(), result.MonitorID)

	qaResult := server.WaitForCheck(t, monitor.ID)
	assert.Equal(t, qa.StatusUp, qaResult.Status)

	results := server.Request(t, http.MethodGet, "/api/v1/monitors/"+monitor.ID.String()+"/results", nil, "")
	require.Equal(t, http.StatusOK, results.Status, string(results.Body))
	var resultsPayload struct {
		Items []struct {
			Status string `json:"status"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(results.Body, &resultsPayload))
	require.NotEmpty(t, resultsPayload.Items)
	assert.Equal(t, "up", resultsPayload.Items[0].Status)

	uptime := server.Request(t, http.MethodGet, "/api/v1/monitors/"+monitor.ID.String()+"/uptime?days=7", nil, "")
	require.Equal(t, http.StatusOK, uptime.Status, string(uptime.Body))
	var uptimePayload struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(uptime.Body, &uptimePayload))
	assert.Len(t, uptimePayload.Items, 7)

	updated := server.Request(t, http.MethodPatch, "/api/v1/monitors/"+monitor.ID.String(), map[string]any{
		"name": "QA fixture renamed",
	}, session.CSRFToken)
	require.Equal(t, http.StatusOK, updated.Status, string(updated.Body))
	var updatePayload struct {
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal(updated.Body, &updatePayload))
	assert.Equal(t, "QA fixture renamed", updatePayload.Name)

	deleted := server.Request(t, http.MethodDelete, "/api/v1/monitors/"+monitor.ID.String(), nil, session.CSRFToken)
	assert.Equal(t, http.StatusNoContent, deleted.Status)

	missing := server.Request(t, http.MethodGet, "/api/v1/monitors/"+monitor.ID.String(), nil, "")
	assert.Equal(t, http.StatusNotFound, missing.Status)
}

func TestAPICreatesEveryMonitorType(t *testing.T) {
	server := qa.NewTestServer(t)
	owner := server.CreateUser(t, "owner")
	session := server.Login(t, owner.User.Email, owner.Password)

	tests := []struct {
		name   string
		config map[string]any
	}{
		{name: "http", config: map[string]any{"url": "https://example.com/health"}},
		{name: "tcp", config: map[string]any{"host": "127.0.0.1", "port": 8099}},
		{name: "icmp", config: map[string]any{"host": "127.0.0.1"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			created := server.Request(t, http.MethodPost, "/api/v1/monitors", map[string]any{
				"name":   "Type " + test.name,
				"type":   test.name,
				"config": test.config,
			}, session.CSRFToken)
			require.Equal(t, http.StatusCreated, created.Status, string(created.Body))

			var monitor struct {
				ID   uuid.UUID `json:"id"`
				Type string    `json:"type"`
			}
			require.NoError(t, json.Unmarshal(created.Body, &monitor))
			assert.Equal(t, test.name, monitor.Type)

			deleted := server.Request(t, http.MethodDelete,
				"/api/v1/monitors/"+monitor.ID.String(), nil, session.CSRFToken)
			assert.Equal(t, http.StatusNoContent, deleted.Status)
		})
	}
}

func TestAPIMonitorValidationAndAuth(t *testing.T) {
	server := qa.NewTestServer(t)
	owner := server.CreateUser(t, "owner")
	session := server.Login(t, owner.User.Email, owner.Password)

	invalid := server.Request(t, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name":   "Invalid target",
		"type":   "http",
		"config": map[string]any{"url": "ftp://example.com/health"},
	}, session.CSRFToken)
	require.Equal(t, http.StatusUnprocessableEntity, invalid.Status, string(invalid.Body))
	assert.Contains(t, invalid.Header.Get("Content-Type"), "application/problem+json")
	var problem struct {
		Type   string `json:"type"`
		Status int    `json:"status"`
		Detail string `json:"detail"`
	}
	require.NoError(t, json.Unmarshal(invalid.Body, &problem))
	assert.Equal(t, "https://statman.dev/errors/validation", problem.Type)
	assert.Equal(t, http.StatusUnprocessableEntity, problem.Status)
	assert.NotEmpty(t, problem.Detail)

	response, err := http.Get(server.HTTP.URL + "/api/v1/monitors")
	require.NoError(t, err)
	defer response.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, response.StatusCode)

	unknownType := server.Request(t, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name":   "Unknown",
		"type":   "udp",
		"config": map[string]any{},
	}, session.CSRFToken)
	assert.Equal(t, http.StatusUnprocessableEntity, unknownType.Status)
}
