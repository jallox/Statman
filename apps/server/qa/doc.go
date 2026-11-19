// Package qa provides the public integration-test harness for Statman.
//
// The reusable harness lives inside apps/server so it can import internal
// packages while remaining importable from tests/integration. The concrete
// helpers are guarded by the "integration" build tag because they require
// Docker (testcontainers).
package qa
