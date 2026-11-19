//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

func TestSSRFGuardBlocksPrivateTargetsByDefault(t *testing.T) {
	database := qa.NewTestDB(t)
	server := qa.NewTestServerWithDB(t, database)

	monitor := server.CreateMonitor(t, "private-target", qa.MonitorOptions{
		Config:           json.RawMessage(`{"url":"http://127.0.0.1:8099/health"}`),
		FailureThreshold: 1,
	})

	runner := qa.NewRunnerFor(database, qa.NewDefaultRegistry(), qa.NewFakeClock(time.Now().UTC()))
	result, err := runner.RunOnce(context.Background(), monitor.ID)
	require.NoError(t, err)

	assert.Equal(t, qa.StatusDown, result.Status)
	assert.Equal(t, "blocked_address", result.Error)

	state, err := database.Repos.States.Get(context.Background(), monitor.ID)
	require.NoError(t, err)
	assert.Equal(t, qa.StatusDown, state.Status)
}
