#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"; cd "$repo_root"
fail(){ printf 'events validation error: %s\n' "$*" >&2; exit 1; }

grep -q 'Stage 15 — SATISFIED EARLY' docs/roadmap.md || fail 'Stage 15 early satisfaction is not recorded'
grep -q 'Stage 16 — SATISFIED EARLY' docs/roadmap.md || fail 'Stage 16 early satisfaction is not recorded'
grep -q '\[x\] Stage 17 — Durable Audit and Platform Events' docs/roadmap.md || fail 'Stage 17 is not complete'
grep -q 'const SchemaVersion = 1' apps/platform-api/internal/events/model.go || fail 'event schema version 1 missing'
grep -q 'dedupe_key TEXT NOT NULL UNIQUE' apps/platform-api/migrations/000001_events.up.sql || fail 'database dedupe constraint missing'
grep -q 'BIGSERIAL PRIMARY KEY' apps/platform-api/migrations/000001_events.up.sql || fail 'stable event sequence missing'
grep -q 'ON CONFLICT(dedupe_key) DO NOTHING' apps/platform-api/internal/events/postgres.go || fail 'append-only dedupe behavior missing'
! grep -Eq 'UPDATE platform_events|DELETE FROM platform_events' apps/platform-api/internal/events/postgres.go || fail 'application mutates historical events'
grep -q 'BeforeSequence' apps/platform-api/internal/events/model.go || fail 'keyset pagination missing'
grep -q 'invalid_cursor' apps/platform-api/internal/activity/service.go || fail 'query-bound cursor errors missing'
! grep -R -Eq '(database/sql|pgx|EventStore|internal/events)' operator --include='*.go' || fail 'operator depends on event storage'
! grep -Ei '`json:"(audit|event|database|actor|history)' operator/api/v1alpha1/tenant_types.go || fail 'Tenant CRD Go contract contains history fields'
! rg -n '(postgres|EVENT_DATABASE_URL|github\.com|argocd|kubernetes\.default|@kubernetes)' apps/web/src --glob '!**/*.test.*' || fail 'browser accesses infrastructure directly'
! rg -ni '(authorization|password|privateKey|kubeconfig|token|secret)[[:space:]]*:' apps/platform-api/internal/events --glob '!**/*_test.go' || fail 'event implementation contains embedded sensitive data'
grep -q 'EVENT_STORE_MODE: postgres' apps/platform-api/config/config-map.yaml || fail 'production event store is not PostgreSQL'
grep -q 'secretKeyRef:' apps/platform-api/config/deployment.yaml || fail 'database DSN Secret boundary missing'
grep -q '/platform-api-migrate' apps/platform-api/config/migration-job.yaml || fail 'explicit migration Job missing'
grep -q 'CREATE TABLE platform_events' apps/platform-api/migrations/000001_events.up.sql || fail 'event migration invalid'
grep -q 'CREATE TABLE tenant_event_checkpoints' apps/platform-api/migrations/000001_events.up.sql || fail 'checkpoint migration missing'
./scripts/validation/validate-gitops.sh >/dev/null
./scripts/validation/validate-operator-ha.sh >/dev/null
for protected in operator/config/crd/bases/platform.example.io_tenants.yaml operator/internal/webhook/v1alpha1/tenant_webhook.go operator/config/manager/manager.yaml;do git diff --quiet 3dafe84 -- "$protected"||fail "protected pre-event file changed: $protected";done
controller=operator/internal/controller/tenant_controller.go
cmp -s "$controller" <(git show 3dafe84:"$controller" | sed 's/resources=tenants,verbs=get;list;watch$/resources=tenants,verbs=get;list;watch;update/') || fail "protected controller changed beyond the Tenant update RBAC fix: $controller"
printf 'Durable audit, lifecycle, migration, cursor, and source-of-truth boundaries passed.\n'
