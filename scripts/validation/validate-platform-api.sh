#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail(){ printf 'platform API validation error: %s\n' "$*" >&2; exit 1; }
api=apps/platform-api
[[ -f "$api/openapi/platform-api-v1.yaml" && -f "$api/config/kustomization.yaml" ]] || fail 'contract or deployment is missing'
unformatted="$(find "$api" -name '*.go' -type f -print0 | xargs -0 gofmt -l)"
[[ -z "$unformatted" ]] || fail "Go sources are not formatted: $unformatted"
(cd "$api" && go mod verify && go test ./...)
for value in small medium large restricted internal public-api read-only standard elevated-operations retain delete; do
  grep -q "$value" "$api/openapi/platform-api-v1.yaml" || fail "OpenAPI is missing $value"
  grep -q "$value" apps/web/src/domain/platform.ts || fail "TypeScript contract is missing $value"
done
for condition in NamespaceReady CapacityReady AccessReady NetworkReady Ready; do grep -q "$condition" apps/web/src/domain/platform.ts || fail "TypeScript contract is missing $condition"; done
role="$api/config/rbac.yaml"
grep -q 'resources: \[tenants\]' "$role" || fail 'RBAC is not Tenant-only'
if grep -Eq '(\*|deletecollection|bind|escalate|impersonate|namespaces|resourcequotas|limitranges|rolebindings|networkpolicies)' "$role"; then fail 'RBAC contains forbidden authority'; fi
deployment="$api/config/deployment.yaml"
for control in 'runAsNonRoot: true' 'allowPrivilegeEscalation: false' 'readOnlyRootFilesystem: true' 'drop: \[ALL\]' 'type: RuntimeDefault'; do grep -q "$control" "$deployment" || fail "deployment is missing $control"; done
grep -q 'type: ClusterIP' "$api/config/service.yaml" || fail 'service is not ClusterIP'
if grep -R -Eq '(LoadBalancer|kind: Ingress|kubeconfig:|client-certificate-data|client-key-data)' "$api/config"; then fail 'deployment exposes ingress or credentials'; fi
if rg -n '(kubernetes\.default|kubeconfig|client-go|prometheus/api|aws-sdk|@kubernetes)' apps/web/src --glob '!**/*.test.*'; then fail 'browser source accesses infrastructure directly'; fi
printf 'Platform API tests, OpenAPI compatibility, RBAC, manifests, and browser boundaries passed.\n'
