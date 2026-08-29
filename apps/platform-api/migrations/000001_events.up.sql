CREATE TABLE platform_events (
  sequence BIGSERIAL PRIMARY KEY,
  event_id TEXT NOT NULL UNIQUE,
  dedupe_key TEXT NOT NULL UNIQUE,
  schema_version INTEGER NOT NULL CHECK (schema_version = 1),
  category TEXT NOT NULL CHECK (category IN ('audit', 'gitops', 'lifecycle')),
  event_type TEXT NOT NULL,
  occurred_at TIMESTAMPTZ NOT NULL,
  recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  source TEXT NOT NULL,
  outcome TEXT NOT NULL,
  tenant_name TEXT NOT NULL DEFAULT '',
  tenant_uid TEXT NOT NULL DEFAULT '',
  team TEXT NOT NULL DEFAULT '',
  environment TEXT NOT NULL DEFAULT '',
  actor_kind TEXT NOT NULL DEFAULT '',
  actor_id TEXT NOT NULL DEFAULT '',
  request_id TEXT NOT NULL DEFAULT '',
  operation_id TEXT NOT NULL DEFAULT '',
  gitops_change_reference TEXT NOT NULL DEFAULT '',
  details JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX platform_events_tenant_sequence_idx ON platform_events (tenant_name, sequence DESC);
CREATE INDEX platform_events_uid_sequence_idx ON platform_events (tenant_uid, sequence DESC);
CREATE INDEX platform_events_team_environment_sequence_idx ON platform_events (team, environment, sequence DESC);
CREATE INDEX platform_events_category_type_sequence_idx ON platform_events (category, event_type, sequence DESC);
CREATE INDEX platform_events_occurred_at_idx ON platform_events (occurred_at DESC);
CREATE INDEX platform_events_gitops_reference_sequence_idx ON platform_events (gitops_change_reference, sequence DESC) WHERE gitops_change_reference <> '';

CREATE TABLE tenant_event_checkpoints (
  tenant_uid TEXT PRIMARY KEY,
  tenant_name TEXT NOT NULL,
  observation JSONB NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

REVOKE UPDATE, DELETE, TRUNCATE ON platform_events FROM PUBLIC;
