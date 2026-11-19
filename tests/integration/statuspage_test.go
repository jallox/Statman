//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

func TestStatusPageRendersPublicViewAndJSON(t *testing.T) {
	server := qa.NewTestServer(t)
	ctx := context.Background()

	monitor := server.CreateMonitor(t, "status-page-api", qa.MonitorOptions{})
	_, _, err := server.DB.Repos.States.ApplyResult(ctx, monitor.ID, qa.CheckResult{
		Status:    qa.StatusUp,
		LatencyMS: 22,
		CheckedAt: time.Now().UTC(),
	}, 1, 1, nil)
	require.NoError(t, err)

	page := &qa.StatusPage{
		Name:     "Acme Status",
		Slug:     "acme-qa",
		IsPublic: true,
		Config: qa.StatusPageConfig{
			Title:       "Acme Status",
			Description: "Live platform health.",
			ShowUptime:  true,
			UptimeDays:  7,
		},
	}
	require.NoError(t, server.DB.Repos.StatusPages.Create(ctx, page))
	component := &qa.StatusPageComponent{
		StatusPageID: page.ID,
		Name:         "Public API",
		Description:  "Customer-facing API",
		MonitorID:    &monitor.ID,
		SortOrder:    1,
		ShowUptime:   true,
	}
	require.NoError(t, server.DB.Repos.StatusPages.CreateComponent(ctx, component))

	jsonResponse := server.Request(t, http.MethodGet, "/api/public/status-pages/acme-qa", nil, "")
	require.Equal(t, http.StatusOK, jsonResponse.Status, string(jsonResponse.Body))
	var payload struct {
		Slug       string `json:"slug"`
		Name       string `json:"name"`
		Status     string `json:"status"`
		Components []struct {
			Name       string   `json:"name"`
			Status     string   `json:"status"`
			UptimePct  *float64 `json:"uptime_pct"`
			UptimeDays *int     `json:"uptime_days"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(jsonResponse.Body, &payload))
	assert.Equal(t, "acme-qa", payload.Slug)
	assert.Equal(t, "up", payload.Status)
	require.Len(t, payload.Components, 1)
	assert.Equal(t, "Public API", payload.Components[0].Name)
	assert.Equal(t, "up", payload.Components[0].Status)
	require.NotNil(t, payload.Components[0].UptimePct)
	assert.InDelta(t, 100, *payload.Components[0].UptimePct, 0.01)

	htmlResponse := server.Request(t, http.MethodGet, "/status/acme-qa", nil, "")
	require.Equal(t, http.StatusOK, htmlResponse.Status)
	assert.Contains(t, htmlResponse.Header.Get("Content-Type"), "text/html")
	assert.Equal(t, "DENY", htmlResponse.Header.Get("X-Frame-Options"))
	body := string(htmlResponse.Body)
	assert.Contains(t, body, "Acme Status")
	assert.Contains(t, body, "Public API")

	dotJSON := server.Request(t, http.MethodGet, "/status/acme-qa.json", nil, "")
	assert.Equal(t, http.StatusOK, dotJSON.Status)
	assert.Contains(t, strings.ToLower(dotJSON.Header.Get("Content-Type")), "application/json")

	private := &qa.StatusPage{Name: "Private", Slug: "private-qa", IsPublic: false}
	require.NoError(t, server.DB.Repos.StatusPages.Create(ctx, private))
	hidden := server.Request(t, http.MethodGet, "/api/public/status-pages/private-qa", nil, "")
	assert.Equal(t, http.StatusNotFound, hidden.Status)
}
