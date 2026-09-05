#!/usr/bin/env bash
set -euo pipefail

fail() { printf 'Stage 19 acceptance validation error: %s\n' "$*" >&2; exit 1; }

harness=scripts/acceptance/stage-19-live-kubernetes.sh
doc=docs/acceptance/stage-19-live-kubernetes.md
workflow=.github/workflows/stage19-live-acceptance.yml
[[ -x "$harness" ]] || fail "$harness must exist and be executable"
[[ -f "$doc" ]] || fail "$doc is missing"
[[ -f "$workflow" ]] || fail "$workflow is missing"
bash -n "$harness"
for text in 'KUBECONFIG' 'create cluster' 'failurePolicy' 'deletion-approved-uid' \
  'auth can-i' 'pod-security' 'coordination.k8s.io' \
  'artifacts/acceptance' 'PRESERVE_CLUSTER' 'operator-metrics-reader' \
  'Authorization: Bearer' '--cacert' 'controller_runtime_reconcile_total' \
  'tenant_platform_managed_resource_mutations_total'; do
  grep -q -- "$text" "$harness" || fail "harness does not cover: $text"
done
rbac_preflight_line=$(grep -n 'auth can-i update tenants.platform.example.io' "$harness" | cut -d: -f1)
baseline_wait_line=$(grep -n "wait_json 180 '{.status.phase}' Ready get tenant payments-development" "$harness" | cut -d: -f1)
[[ -n "$rbac_preflight_line" ]] || fail 'controller Tenant update RBAC preflight is missing'
[[ "$rbac_preflight_line" -lt "$baseline_wait_line" ]] || fail 'controller Tenant update RBAC preflight must run before the baseline Ready wait'
grep -q 'Stage 19 — Live Kubernetes Acceptance' docs/roadmap.md || fail 'roadmap entry missing'
grep -q '| Capability | Result | Evidence |' "$doc" || fail 'acceptance matrix missing'
for text in 'workflow_dispatch:' 'push:' 'stage19-live-acceptance' 'ubuntu-latest' 'go-version-file: operator/go.mod' \
  'KIND_VERSION: v0.33.0' 'K8S_IMAGE: kindest/node:v1.34.0' \
  'timeout 15s docker info' 'run: make acceptance-live' 'if: always()' \
  'actions/upload-artifact@v4'; do
  grep -Fq "$text" "$workflow" || fail "remote workflow does not cover: $text"
done
printf 'Stage 19 live acceptance harness static validation passed (no cluster created).\n'
