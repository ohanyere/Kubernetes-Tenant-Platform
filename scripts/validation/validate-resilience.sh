#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

fail() { printf 'resilience validation failed: %s\n' "$1" >&2; exit 1; }

rg -q '"dev:mock":"PLATFORM_CLIENT_MODE=mock' apps/web/package.json || fail 'explicit npm mock mode is missing'
rg -q 'configuredMode.*PLATFORM_CLIENT_MODE' apps/web/src/platform/platform-client.ts || fail 'client selection is not explicit'
rg -q 'mode === undefined.*http' apps/web/src/platform/platform-client.ts || fail 'HTTP is not the default mode'
rg -q 'Local demo · simulated platform state' apps/web/src/components/app-shell.tsx || fail 'demo indicator is missing'
for condition in NamespaceReady CapacityReady AccessReady NetworkReady '"Ready"'; do
  rg -q "$condition" apps/web/src/platform/mock-client.ts || fail "demo readiness condition $condition is missing"
done
rg -q 'tenant.create.requested' apps/web/src/platform/mock-data.ts || fail 'durable activity contract is absent'
rg -q 'event-store-degraded.*ownership-conflict.*deletion' apps/web/src/platform/demo/scenarios.ts || fail 'bounded failure scenarios are absent'

test ! -e apps/web/src/app-demo || fail 'duplicate demo UI tree exists'
if rg -q '/inject-failure|inject-failure' apps/platform-api operator --glob '!**/*_test.go'; then
  fail 'production failure-injection endpoint or control found'
fi
if git diff --quiet f31328d -- operator/api operator/config/crd operator/internal/controller operator/internal/webhook operator/config/manager operator/config/default; then :; else
  fail 'Tenant CRD, controller, webhook, or Stage 13 HA boundary changed'
fi

rg -q 'TestAuditFailurePreventsGitOpsMutation' apps/platform-api/internal/tenant/service_test.go || fail 'pre-mutation audit failure proof missing'
rg -q 'TestRetryRepairsMissingOutcomeWithoutDuplicateChange' apps/platform-api/internal/tenant/service_test.go || fail 'post-side-effect recovery proof missing'
rg -q 'TestRetryAfterCommitDoesNotDuplicateCommit' apps/platform-api/internal/desiredstate/gitops_test.go || fail 'partial Git failure proof missing'
rg -q 'TestProviderMapsNetworkFailuresAndSecretsToStableSafeErrors' apps/platform-api/internal/github/provider_test.go || fail 'safe network failure proof missing'
rg -q 'TestObserverRetriesOutageWithBoundedBackoffAndDedupe' apps/platform-api/internal/events/observer_test.go || fail 'lifecycle replay proof missing'
rg -q 'TestChangeObserverRetriesDependenciesWithoutFabricatingTerminalState' apps/platform-api/internal/events/change_observer_test.go || fail 'GitOps observer outage proof missing'

printf 'resilience validation passed (deterministic adapters; no live cluster)\n'
