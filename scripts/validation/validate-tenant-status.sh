#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'tenant status validation error: %s\n' "$*" >&2; exit 1; }

api=operator/api/v1alpha1/tenant_types.go
controller=operator/internal/controller/tenant_controller.go
tests=operator/internal/controller/tenant_controller_test.go
role=operator/config/rbac/role.yaml
docs=docs/architecture/tenant-status.md

[[ -f "$docs" ]] || fail 'status contract documentation is missing'
for pair in \
  'ConditionNamespaceReady = "NamespaceReady"' \
  'ConditionCapacityReady  = "CapacityReady"' \
  'ConditionAccessReady    = "AccessReady"' \
  'ConditionNetworkReady   = "NetworkReady"' \
  'ConditionReady          = "Ready"'; do
  grep -Fq "$pair" "$api" || fail "missing exact condition constant: $pair"
done
grep -q 'ObservedGeneration: s.tenant.Generation' "$controller" || fail 'condition generation is not current'
grep -q 'Status.ObservedGeneration = tenant.Generation' "$controller" || fail 'status generation is not current'
grep -q 'Status().Patch' "$controller" || fail 'status subresource patch is missing'
grep -q 'Semantic.DeepEqual(before.Status, tenant.Status)' "$controller" || fail 'idempotent status comparison is missing'
grep -q 'meta.SetStatusCondition' "$controller" || fail 'standard condition helper is missing'
grep -q 'reasonDependencyNotReady' "$controller" || fail 'dependency Unknown semantics are missing'
grep -q 'reasonComponentsReady' "$controller" || fail 'Ready aggregation reason is missing'
grep -q 'WithStatusSubresource' "$tests" || fail 'realistic status-subresource fake tests are missing'
grep -q 'advances observed generations without mutating spec' "$tests" || fail 'generation/spec-preservation test is missing'
grep -q 'reports dependency-aware capability failures' "$tests" || fail 'failure/recovery test is missing'

status_rule_count="$(awk '
  /resources:/ { resources=1; next }
  resources && /- tenants\/status/ { found=1; resources=0; next }
  found && /verbs:/ { verbs=1; next }
  verbs && /- patch/ { count++; found=0; verbs=0 }
  END { print count+0 }
' "$role")"
[[ "$status_rule_count" == 1 ]] || fail 'generated RBAC must grant exactly one tenants/status patch rule'
if grep -Eq 'tenants/finalizers|^  - (delete|deletecollection|update|\*)$' "$role"; then
  fail 'status RBAC includes finalizer, deletion, update, or wildcard privileges'
fi
if git grep -nE 'AddFinalizer|RemoveFinalizer|Delete\(ctx|Eventf?\(|NewWebhookManagedBy|GenerationChangedPredicate' -- \
  operator/internal/controller/tenant_controller.go operator/cmd/main.go; then
  fail 'Stage 8 deletion, Events, webhook, or generation-only predicate work exists'
fi
[[ "$(grep -c 'platformv1alpha1.Condition.*Ready' "$controller")" -ge 5 ]] || fail 'bounded condition set is incomplete'
printf 'Tenant capability conditions, generation semantics, status patching, tests, and RBAC passed.\n'
