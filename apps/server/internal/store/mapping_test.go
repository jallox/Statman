package store

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/internal/domain"
)

func TestClampLimit(t *testing.T) {
	assert.Equal(t, int32(defaultLimit), clampLimit(0))
	assert.Equal(t, int32(defaultLimit), clampLimit(-10))
	assert.Equal(t, int32(25), clampLimit(25))
	assert.Equal(t, int32(maxLimit), clampLimit(maxLimit+1))
}

func TestPageCursorRoundTrip(t *testing.T) {
	id := uuid.New()
	createdAt := time.Date(2026, time.November, 13, 10, 20, 30, 123456789, time.UTC)

	cursor, err := decodePageCursor(EncodeCursor(createdAt, id))
	require.NoError(t, err)
	require.NotNil(t, cursor)
	assert.True(t, createdAt.Equal(cursor.CreatedAt))
	assert.Equal(t, id, cursor.ID)
}

func TestPageCursorAcceptsRawUUID(t *testing.T) {
	id := uuid.New()

	cursor, err := decodePageCursor(id.String())
	require.NoError(t, err)
	require.NotNil(t, cursor)
	assert.Equal(t, id, cursor.ID)
	assert.True(t, cursor.CreatedAt.IsZero())
}

func TestPageCursorRejectsInvalidValue(t *testing.T) {
	_, err := decodePageCursor("not-a-cursor")
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrValidation))
}

func TestIDCursorRoundTrip(t *testing.T) {
	cursor, err := decodeIDCursor(EncodeIDCursor(42))
	require.NoError(t, err)
	require.NotNil(t, cursor)
	assert.Equal(t, int64(42), *cursor)

	cursor, err = decodeIDCursor("17")
	require.NoError(t, err)
	assert.Equal(t, int64(17), *cursor)

	_, err = decodeIDCursor("not-an-id")
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrValidation))
}

func TestMapError(t *testing.T) {
	assert.True(t, errors.Is(mapError(pgx.ErrNoRows), domain.ErrNotFound))

	conflict := mapError(&pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"})
	assert.True(t, errors.Is(conflict, domain.ErrConflict))

	validation := mapError(&pgconn.PgError{Code: "23514", Message: "check violated"})
	assert.True(t, errors.Is(validation, domain.ErrValidation))

	other := errors.New("boom")
	assert.Equal(t, other, mapError(other))
}

func TestNormalizeResultStatus(t *testing.T) {
	up := domain.CheckResult{Status: domain.StatusUp, LatencyMS: 20}
	require.NoError(t, normalizeResultStatus(&up, nil))
	assert.Equal(t, domain.StatusUp, up.Status)

	threshold := 100
	degraded := domain.CheckResult{Status: domain.StatusUp, LatencyMS: 150}
	require.NoError(t, normalizeResultStatus(&degraded, &threshold))
	assert.Equal(t, domain.StatusDegraded, degraded.Status)

	invalid := domain.CheckResult{Status: "bogus"}
	err := normalizeResultStatus(&invalid, nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrValidation))
}

func TestPrepareResultDefaults(t *testing.T) {
	result := domain.CheckResult{}
	require.NoError(t, prepareResult(&result))
	assert.False(t, result.CheckedAt.IsZero())
	assert.Equal(t, DefaultLocationID, result.LocationID)
	require.NotNil(t, result.Metadata)
	assert.Empty(t, result.Metadata)
}

func TestMonitorMapping(t *testing.T) {
	id := uuid.New()
	groupID := uuid.New()
	degraded := int32(500)
	row := Monitor{
		ID:                id,
		GroupID:           &groupID,
		Name:              "api",
		Description:       "public api",
		Type:              string(domain.MonitorTypeHTTP),
		Config:            json.RawMessage(`{"url":"https://example.com"}`),
		IntervalSeconds:   60,
		TimeoutMs:         5000,
		FailureThreshold:  3,
		RecoveryThreshold: 2,
		DegradedLatencyMs: &degraded,
		Enabled:           true,
		Tags:              []string{"prod"},
		NextRunAt:         time.Date(2026, time.November, 13, 12, 0, 0, 0, time.UTC),
		CreatedAt:         time.Date(2026, time.November, 12, 12, 0, 0, 0, time.UTC),
		UpdatedAt:         time.Date(2026, time.November, 12, 12, 0, 0, 0, time.UTC),
	}

	monitor := monitorFromRow(row)
	assert.Equal(t, id, monitor.ID)
	assert.Equal(t, domain.MonitorTypeHTTP, monitor.Type)
	assert.Equal(t, 60, monitor.IntervalSeconds)
	assert.Equal(t, 5000, monitor.TimeoutMS)
	require.NotNil(t, monitor.DegradedLatencyMS)
	assert.Equal(t, 500, *monitor.DegradedLatencyMS)
	assert.Equal(t, []string{"prod"}, monitor.Tags)
	assert.JSONEq(t, `{"url":"https://example.com"}`, string(monitor.Config))

	params := monitorToUpdateParams(monitor)
	assert.Equal(t, string(domain.MonitorTypeHTTP), params.Type)
	require.NotNil(t, params.DegradedLatencyMs)
	assert.Equal(t, int32(500), *params.DegradedLatencyMs)
}

func TestMonitorCreateParamsDefaults(t *testing.T) {
	monitor := domain.Monitor{
		Name:              "api",
		Type:              domain.MonitorTypeHTTP,
		FailureThreshold:  3,
		RecoveryThreshold: 1,
		Tags:              nil,
	}

	params := monitorToCreateParams(monitor)
	assert.Nil(t, params.NextRunAt)
	assert.Empty(t, params.Tags)
	assert.JSONEq(t, `{}`, string(params.Config))
}

func TestJSONHelpers(t *testing.T) {
	assert.JSONEq(t, `{}`, string(rawJSON(nil)))
	assert.JSONEq(t, `{}`, string(rawJSON(json.RawMessage("null"))))
	assert.JSONEq(t, `{"a":1}`, string(rawJSON(json.RawMessage(`{"a":1}`))))

	encoded, err := encodeMap(nil)
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(encoded))

	encoded, err = encodeMap(map[string]any{"status_code": float64(200)})
	require.NoError(t, err)
	assert.Equal(t, float64(200), decodeMap(encoded)["status_code"])
	assert.Empty(t, decodeMap(json.RawMessage("not json")))
}

func TestStatusPageConfigRaw(t *testing.T) {
	raw, err := statusPageConfigRaw(domain.StatusPageConfig{})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(raw))

	raw, err = statusPageConfigRaw(domain.StatusPageConfig{Title: "Status", ShowUptime: true})
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"title":"Status"`)
}
