// Package shared holds Worldloom's data model (the Go mirror of packages/shared/src/schemas.ts),
// validation, slugs, the spoiler reveal evaluator and field coercion.
package shared

// AppName is the single source of truth for the product name.
const AppName = "Worldloom"

const (
	APIPrefix          = "/api/v1"
	WorldSchemaVersion = 1
	DataDirEnv         = "WORLDLOOM_DATA_DIR"
)
