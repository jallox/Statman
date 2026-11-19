//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

func TestStoreApplyResultTransitions(t *testing.T) {
	database := qa.NewTestDB(t)
	ctx := context.Background()

	degradedAt := 100
	server := qa.NewTestServerWithDB(t, database)
	monitor := server.CreateMonitor(t, "apply-result", qa.MonitorOptions{
		FailureThreshold:  2,
		RecoveryThreshold: 1,
		DegradedLatencyMS: &degradedAt,
	})

	initial, err := database.Repos.States.Get(ctx, monitor.ID)
	require.NoError(t, err)
	assert.Equal(t, qa.StatusUnknown, initial.Status)

	apply := func(result qa.CheckResult) (qa.MonitorState, bool) {
		state, changed, err := database.Repos.States.ApplyResult(
			ctx, monitor.ID, result, monitor.FailureThreshold, monitor.RecoveryThreshold, monitor.DegradedLatencyMS,
		)
		require.NoError(t, err)
		return state, changed
	}
	at := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)

	state, changed := apply(qa.CheckResult{Status: qa.StatusUp, LatencyMS: 25, CheckedAt: at})
	assert.True(t, changed)
	assert.Equal(t, qa.StatusUp, state.Status)

	state, changed = apply(qa.CheckResult{Status: qa.StatusDown, CheckedAt: at.Add(time.Minute)})
	assert.False(t, changed, "first failure must not cross a threshold of two")
	assert.Equal(t, qa.StatusUp, state.Status)
	assert.Equal(t, 1, state.ConsecutiveFailures)

	state, changed = apply(qa.CheckResult{Status: qa.StatusDown, CheckedAt: at.Add(2 * time.Minute)})
	assert.True(t, changed)
	assert.Equal(t, qa.StatusDown, state.Status)
	assert.Equal(t, 2, state.ConsecutiveFailures)

	state, changed = apply(qa.CheckResult{Status: qa.StatusUp, LatencyMS: 20, CheckedAt: at.Add(3 * time.Minute)})
	assert.True(t, changed)
	assert.Equal(t, qa.StatusUp, state.Status)
	assert.Equal(t, 0, state.ConsecutiveFailures)

	state, changed = apply(qa.CheckResult{Status: qa.StatusUp, LatencyMS: 150, CheckedAt: at.Add(4 * time.Minute)})
	assert.True(t, changed)
	assert.Equal(t, qa.StatusDegraded, state.Status)

	results, cursor, err := database.Repos.Results.ListByMonitor(
		ctx, monitor.ID, time.Unix(0, 0), at.Add(time.Hour), 10, "",
	)
	require.NoError(t, err)
	assert.Empty(t, cursor)
	assert.Len(t, results, 5, "every ApplyResult must persist exactly one immutable result")

	uptime, err := database.Repos.Results.DailyUptime(ctx, monitor.ID, 1, at.Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, uptime, 1)
	assert.Equal(t, 5, uptime[0].TotalChecks)
	assert.Equal(t, 3, uptime[0].UpChecks, "up and degraded results both count as available")
	assert.InDelta(t, 60, uptime[0].UptimePct, 0.01)
}
