package ratelimit_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/viettechno/vietedu/backend/internal/platform/ratelimit"
)

func TestLimiter(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	limiter := ratelimit.New(2, time.Minute, func() time.Time { return now })

	assert.True(t, limiter.Allow("a"))
	assert.True(t, limiter.Allow("a"))
	assert.False(t, limiter.Allow("a"))
	assert.True(t, limiter.Allow("b"), "keys are independent")

	limiter.Reset("a")
	assert.True(t, limiter.Allow("a"))
	assert.True(t, limiter.Allow("a"))

	now = now.Add(time.Minute - 1)

	assert.False(t, limiter.Allow("a"))

	now = now.Add(1)

	assert.True(t, limiter.Allow("a"), "a new window starts")
}
