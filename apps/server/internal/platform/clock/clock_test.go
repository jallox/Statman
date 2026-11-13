package clock

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSystemClockReturnsUTC(t *testing.T) {
	now := SystemClock{}.Now()
	assert.Equal(t, time.UTC, now.Location())
	assert.WithinDuration(t, time.Now(), now, time.Second)
}

func TestFakeClock(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("CET", 3600))
	clock := NewFakeClock(start)

	assert.Equal(t, start.UTC(), clock.Now())

	clock.Advance(90 * time.Minute)
	assert.Equal(t, start.UTC().Add(90*time.Minute), clock.Now())

	next := time.Date(2027, 5, 6, 7, 8, 9, 0, time.UTC)
	clock.Set(next)
	assert.Equal(t, next, clock.Now())
}

func TestFakeClockImplementsDomainClock(t *testing.T) {
	var _ interface{ Now() time.Time } = NewFakeClock(time.Now())
}
