//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

func TestAPIMonitorUptimeCoversNinetyDays(t *testing.T) {
	server := qa.NewTestServer(t)
	owner := server.CreateUser(t, "owner")
	session := server.Login(t, owner.User.Email, owner.Password)
	monitor := server.CreateMonitor(t, "uptime-90d", qa.MonitorOptions{})
	ctx := context.Background()

	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	insert := func(day time.Time, status qa.MonitorStatus) {
		result := qa.CheckResult{
			MonitorID: monitor.ID,
			Status:    status,
			LatencyMS: 12,
			CheckedAt: day.Add(12 * time.Hour),
		}
		require.NoError(t, server.DB.Repos.Results.Insert(ctx, &result))
	}
	insert(today.AddDate(0, 0, -89), qa.StatusUp)
	insert(today.AddDate(0, 0, -45), qa.StatusDown)
	insert(today, qa.StatusUp)

	response := server.Request(t, http.MethodGet,
		"/api/v1/monitors/"+monitor.ID.String()+"/uptime?days=90", nil, session.CSRFToken)
	require.Equal(t, http.StatusOK, response.Status, string(response.Body))

	var payload struct {
		Items []struct {
			Day         string   `json:"day"`
			UptimePct   *float64 `json:"uptime_pct"`
			TotalChecks int      `json:"total_checks"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(response.Body, &payload))
	require.Len(t, payload.Items, 90)
	require.NotNil(t, payload.Items[0].UptimePct)
	assert.InDelta(t, 100, *payload.Items[0].UptimePct, 0.01)
	assert.Equal(t, 1, payload.Items[0].TotalChecks)
	require.NotNil(t, payload.Items[44].UptimePct)
	assert.InDelta(t, 0, *payload.Items[44].UptimePct, 0.01)
	require.NotNil(t, payload.Items[89].UptimePct)
	assert.InDelta(t, 100, *payload.Items[89].UptimePct, 0.01)
}
