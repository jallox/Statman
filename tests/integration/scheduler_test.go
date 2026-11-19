//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

type scriptedHTTPChecker struct {
	result qa.Result
	err    error
}

func (c *scriptedHTTPChecker) Type() string        { return string(qa.MonitorTypeHTTP) }
func (c *scriptedHTTPChecker) DisplayName() string { return "Scripted HTTP" }
func (c *scriptedHTTPChecker) Description() string {
	return "Deterministic checker for scheduler integration tests."
}
func (c *scriptedHTTPChecker) Schema() json.RawMessage        { return json.RawMessage(`{"type":"object"}`) }
func (c *scriptedHTTPChecker) Validate(json.RawMessage) error { return nil }
func (c *scriptedHTTPChecker) Check(context.Context, json.RawMessage) (qa.Result, error) {
	return c.result, c.err
}

func TestSchedulerRunOnceAppliesThresholds(t *testing.T) {
	database := qa.NewTestDB(t)
	server := qa.NewTestServerWithDB(t, database)

	degradedAt := 100
	monitor := server.CreateMonitor(t, "scheduler-thresholds", qa.MonitorOptions{
		FailureThreshold:  2,
		RecoveryThreshold: 1,
		DegradedLatencyMS: &degradedAt,
	})

	checker := &scriptedHTTPChecker{}
	registry := qa.NewEmptyRegistry()
	require.NoError(t, registry.Register(checker))

	fakeClock := qa.NewFakeClock(time.Date(2026, time.November, 18, 9, 0, 0, 0, time.UTC))
	runner := qa.NewRunnerFor(database, registry, fakeClock)

	run := func(result qa.Result, err error) qa.CheckResult {
		checker.result = result
		checker.err = err
		fakeClock.Advance(time.Minute)
		persisted, runErr := runner.RunOnce(context.Background(), monitor.ID)
		require.NoError(t, runErr)
		assert.WithinDuration(t, fakeClock.Now(), persisted.CheckedAt, time.Second)
		return persisted
	}
	state := func() qa.MonitorState {
		current, err := database.Repos.States.Get(context.Background(), monitor.ID)
		require.NoError(t, err)
		return *current
	}

	run(qa.Result{Status: qa.CheckStatusDown}, nil)
	assert.Equal(t, qa.StatusUnknown, state().Status)

	run(qa.Result{Status: qa.CheckStatusDown}, nil)
	require.Equal(t, qa.StatusDown, state().Status)

	run(qa.Result{Status: qa.CheckStatusUp, Latency: 15 * time.Millisecond}, nil)
	require.Equal(t, qa.StatusUp, state().Status)

	run(qa.Result{Status: qa.CheckStatusUp, Latency: 150 * time.Millisecond}, nil)
	require.Equal(t, qa.StatusDegraded, state().Status)

	unknown := run(qa.Result{}, errors.New("probe failure"))
	assert.Equal(t, qa.StatusUnknown, unknown.Status)
	assert.Equal(t, "execution_error", unknown.Error)
	assert.Equal(t, qa.StatusDegraded, state().Status, "execution errors must not report a false outage")

	results, _, err := database.Repos.Results.ListByMonitor(
		context.Background(), monitor.ID, time.Unix(0, 0), time.Now().UTC().Add(time.Hour), 20, "",
	)
	require.NoError(t, err)
	assert.Len(t, results, 5)
}

func TestSchedulerSkipsDisabledMonitor(t *testing.T) {
	database := qa.NewTestDB(t)
	server := qa.NewTestServerWithDB(t, database)

	disabled := false
	monitor := server.CreateMonitor(t, "scheduler-disabled", qa.MonitorOptions{Enabled: &disabled})

	result, err := server.Runner.RunOnce(context.Background(), monitor.ID)
	require.NoError(t, err)
	assert.Zero(t, result.ID)

	results, _, err := database.Repos.Results.ListByMonitor(
		context.Background(), monitor.ID, time.Unix(0, 0), time.Now().UTC().Add(time.Hour), 10, "",
	)
	require.NoError(t, err)
	assert.Empty(t, results)
}

var _ qa.Checker = (*scriptedHTTPChecker)(nil)
