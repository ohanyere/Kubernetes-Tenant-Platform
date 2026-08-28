#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail(){ printf 'developer portal validation error: %s\n' "$*" >&2; exit 1; }
web=apps/web
for file in package.json package-lock.json src/platform/client.ts src/platform/mock-client.ts src/domain/platform.ts; do [[ -f "$web/$file" ]] || fail "$file is missing"; done
grep -q 'interface PlatformClient' "$web/src/platform/client.ts" || fail 'PlatformClient boundary is missing'
grep -q 'class MockPlatformClient' "$web/src/platform/mock-client.ts" || fail 'mock adapter is missing'
if grep -R -Eqi '(kubeconfig|client-go|@kubernetes|kubernetes\.default|prometheus/api|cloud.*sdk)' "$web/src"; then fail 'browser source contains a direct infrastructure client'; fi
if grep -R -Eq '(owner\.team|resourceProfile|networkProfile|accessProfile|deletionPolicy)' operator/api/v1alpha1/tenant_types.go >/dev/null; then :; else fail 'current Tenant intent contract is unavailable'; fi
if grep -R -Eq 'leader.?elect|MaxConcurrentReconciles|PodDisruptionBudget' "$web" --exclude-dir=node_modules --exclude=package-lock.json; then fail 'Stage 13 concepts leaked into the portal'; fi
(cd "$web" && npm run typecheck && npm run lint && npm run test && npm run build)
printf 'Developer portal contracts, tests, and production build passed.\n'
