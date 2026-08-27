#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'reconciliation hardening validation error: %s\n' "$*" >&2; exit 1; }

controller=operator/internal/controller/tenant_controller.go
tests=operator/internal/controller/tenant_controller_test.go
main=operator/cmd/main.go
role=operator/config/rbac/role.yaml

grep -q 'APIReader client.Reader' "$controller" || fail 'uncached reader field is missing'
grep -q 'APIReader: mgr.GetAPIReader()' "$main" || fail 'manager APIReader wiring is missing'
grep -A8 'func (r \*TenantReconciler) getOwnedDeletionResource' "$controller" | grep -q 'r.APIReader' || fail 'deletion preflight does not select APIReader'
grep -q 'client.Preconditions{UID: &uid}' "$controller" || fail 'UID delete precondition is missing'
grep -q 'classifyManagedObjectOwnership' "$controller" || fail 'central ownership classification is missing'
grep -q 'ownershipUnmanaged' "$controller" || fail 'unmanaged ownership state is missing'
grep -q 'ownershipConflict' "$controller" || fail 'conflict ownership state is missing'

deletion_line="$(grep -n 'if !tenant.DeletionTimestamp.IsZero()' "$controller" | head -1 | cut -d: -f1)"
finalizer_line="$(grep -n 'if !hasFinalizer(&tenant' "$controller" | head -1 | cut -d: -f1)"
capability_line="$(grep -n 'reconcileErr := r.reconcileCapabilities' "$controller" | head -1 | cut -d: -f1)"
[[ "$deletion_line" -lt "$finalizer_line" && "$finalizer_line" -lt "$capability_line" ]] || fail 'deletion path does not precede provisioning'

if grep -q 'time.Sleep' "$controller"; then fail 'production reconcile contains time.Sleep'; fi
if grep -Eq 'for .*retry|for retry :=' "$controller"; then fail 'manual retry loop exists'; fi
if grep -Eq 'MaxConcurrentReconciles|RateLimiter|prometheus\.New|NewWebhookManagedBy' "$controller"; then
  fail 'out-of-scope tuning, metrics, or webhook work exists'
fi
[[ "$(grep -c 'RequeueAfter:' "$controller")" -eq 2 ]] || fail 'only the two Namespace deletion waits may use RequeueAfter'

for phrase in \
  'writeCounter.totalWrites()).To(BeZero())' \
  'uses fresh reads and UID preconditions for destructive decisions' \
  'blocks all deletion when preflight finds one ownership conflict' \
  'handles a create race only after refetching and validating ownership'; do
  grep -q "$phrase" "$tests" || fail "missing hardening test: $phrase"
done

grep -A8 'resources:' "$role" | grep -q 'tenants/finalizers' || fail 'narrow finalizer RBAC is missing'
if grep -Eq 'deletecollection|^  - \*$' "$role"; then fail 'wildcard or deletecollection permission exists'; fi
[[ -f docs/architecture/reconciliation-hardening.md ]] || fail 'hardening architecture document is missing'
printf 'Stage 9 ownership, read safety, race, write, lifecycle, and scope invariants passed.\n'
