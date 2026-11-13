package migrate

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunRejectsUnknownDirection(t *testing.T) {
	err := Run(context.Background(), "postgres://user:pass@127.0.0.1:1/statman?sslmode=disable&connect_timeout=1", DefaultDir, Direction("sideways"))
	assert.Error(t, err)
}
