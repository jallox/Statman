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

type countingBatchResults struct {
	qa.CheckResultRepository
	PoolExec func(context.Context, time.Time, int) (int64, error)
	calls    int
}

func (r *countingBatchResults) DeleteOlderThanLimit(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	r.calls++
	return r.PoolExec(ctx, cutoff, limit)
}

var _ qa.BatchDeleter = (*countingBatchResults)(nil)

func TestRetentionSweepsInBatches(t *testing.T) {
	database := qa.NewTestDB(t)
	server := qa.NewTestServerWithDB(t, database)
	ctx := context.Background()

	owner := server.CreateUser(t, "owner")
	monitor := server.CreateMonitor(t, "retention", qa.MonitorOptions{})

	now := time.Date(2026, time.November, 18, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		result := qa.CheckResult{
			MonitorID: monitor.ID,
			Status:    qa.StatusUp,
			LatencyMS: 10,
			CheckedAt: now.AddDate(0, 0, -45).Add(time.Duration(i) * time.Minute),
		}
		require.NoError(t, database.Repos.Results.Insert(ctx, &result))
	}
	fresh := qa.CheckResult{
		MonitorID: monitor.ID,
		Status:    qa.StatusUp,
		LatencyMS: 10,
		CheckedAt: now.Add(-time.Hour),
	}
	require.NoError(t, database.Repos.Results.Insert(ctx, &fresh))

	require.NoError(t, database.Repos.Sessions.Create(ctx, &qa.SessionRecord{
		UserID:    owner.User.ID,
		TokenHash: "expired-session",
		CSRFHash:  "expired-csrf",
		ExpiresAt: now.Add(-time.Hour),
	}))
	require.NoError(t, database.Repos.Sessions.Create(ctx, &qa.SessionRecord{
		UserID:    owner.User.ID,
		TokenHash: "active-session",
		CSRFHash:  "active-csrf",
		ExpiresAt: now.Add(time.Hour),
	}))

	batched := &countingBatchResults{CheckResultRepository: database.Repos.Results}
	batched.PoolExec = func(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
		tag, err := database.Pool.Exec(ctx,
			`DELETE FROM check_results WHERE id IN (
				SELECT id FROM check_results WHERE checked_at < $1 ORDER BY checked_at LIMIT $2
			)`, cutoff.UTC(), limit)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), nil
	}

	job, err := qa.NewRetention(qa.RetentionDeps{
		Results:       batched,
		Sessions:      database.Repos.Sessions,
		Clock:         qa.NewFakeClock(now),
		RetentionDays: 30,
		BatchSize:     2,
	})
	require.NoError(t, err)

	sweep, err := job.Run(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(3), sweep.CheckResultsDeleted)
	assert.Equal(t, int64(1), sweep.SessionsDeleted)
	assert.Equal(t, 2, batched.calls, "three old rows with batch size two need two delete calls")

	var remaining int
	require.NoError(t, database.Pool.QueryRow(ctx,
		"SELECT count(*) FROM check_results WHERE monitor_id = $1", monitor.ID).Scan(&remaining))
	assert.Equal(t, 1, remaining, "fresh results must survive the sweep")

	_, err = database.Repos.Sessions.GetByTokenHash(ctx, "expired-session")
	assert.ErrorIs(t, err, qa.ErrNotFound)
	active, err := database.Repos.Sessions.GetByTokenHash(ctx, "active-session")
	require.NoError(t, err)
	assert.Equal(t, "active-session", active.TokenHash)
}
