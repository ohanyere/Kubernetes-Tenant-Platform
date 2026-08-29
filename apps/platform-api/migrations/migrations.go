package migrations

import _ "embed"

// Up000001 is the first explicit, version-controlled event-store migration.
//
//go:embed 000001_events.up.sql
var Up000001 string
