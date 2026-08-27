#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'deletion lifecycle validation error: %s\n' "$*" >&2; exit 1; }

api=operator/api/v1alpha1/tenant_types.go
controller=operator/internal/controller/tenant_controller.go
lifecycle=operator/internal/lifecycle/deletion_approval.go
tests=operator/internal/controller/tenant_controller_test.go
crd=operator/config/crd/bases/platform.example.io_tenants.yaml
role=operator/config/rbac/role.yaml

grep -q 'type TenantDeletionPolicy string' "$api" || fail 'named deletion policy type is missing'
grep -q 'TenantDeletionPolicyRetain TenantDeletionPolicy = "retain"' "$api" || fail 'retain constant is missing'
grep -q 'TenantDeletionPolicyDelete TenantDeletionPolicy = "delete"' "$api" || fail 'delete constant is missing'
grep -q 'kubebuilder:default=retain' "$api" || fail 'retain API default is missing'
grep -q 'deletionPolicy,omitempty' "$api" || fail 'deletionPolicy spec field is missing'
grep -A9 '^              deletionPolicy:' "$crd" | grep -q 'default: retain' || fail 'generated retain default is missing'
grep -A9 '^              deletionPolicy:' "$crd" | grep -q -- '- delete' || fail 'generated delete enum is missing'

grep -q 'platform.example.io/tenant-protection' "$controller" || fail 'stable Tenant finalizer is missing'
grep -q 'platform.example.io/deletion-approved-uid' "$lifecycle" || fail 'UID approval annotation is missing'
grep -q 'tenant.UID == ""' "$lifecycle" || fail 'empty Tenant UID is not rejected'
grep -q '== string(tenant.UID)' "$lifecycle" || fail 'approval is not bound to current Tenant UID'
grep -q 'lifecycle.DestructiveDeletionApproved(tenant)' "$controller" || fail 'controller approval defense is missing'
grep -q 'preflightDeletion' "$controller" || fail 'destructive ownership preflight is missing'
for name in tenant-capacity tenant-defaults tenant-access tenant-team-access tenant-default-deny tenant-allow-dns tenant-allow-local tenant-profile-connectivity; do
  grep -q "$name" "$controller" || fail "preflight resource $name is missing"
done
children_line="$(grep -n 'deletedChild, err := r.deleteManagedChildren' "$controller" | cut -d: -f1)"
namespace_line="$(grep -n 'r.deleteExactObject(ctx, resources.namespace)' "$controller" | cut -d: -f1)"
finalizer_line="$(grep -n 'return ctrl.Result{}, r.removeTenantFinalizer' "$controller" | tail -1 | cut -d: -f1)"
[[ "$children_line" -lt "$namespace_line" && "$namespace_line" -lt "$finalizer_line" ]] || fail 'children/Namespace/finalizer order is not enforced'
grep -q 'reasonDeletionApprovalRequired' "$controller" || fail 'approval-blocked status is missing'
grep -q 'TenantPhaseTerminating' "$controller" || fail 'Terminating phase is missing'
grep -q 'return ctrl.Result{}, r.patchTerminatingStatus.*reasonDeletionApprovalRequired' "$controller" || fail 'approval block must return without a reconciliation error'

for phrase in 'retains resources by default' 'blocks delete policy without current UID approval' 'deletes children before the Namespace' 'blocks all deletion when preflight finds one ownership conflict'; do
  grep -q "$phrase" "$tests" || fail "missing lifecycle test: $phrase"
done
grep -q 'tenants/finalizers' "$role" || fail 'Tenant finalizer subresource RBAC is missing'
grep -A5 'tenants/finalizers' "$role" | grep -q '  - update' || fail 'Tenant finalizer update RBAC is missing'
[[ "$(grep -c '^  - delete$' "$role")" -eq 3 ]] || fail 'delete must be granted only to the three managed child API groups'
if grep -Eq 'deletecollection|^  - \*$' "$role"; then
  fail 'RBAC contains broad or unused lifecycle privileges'
fi
if git grep -nE 'OwnerReferences:|SetControllerReference|Eventf?\(|NewWebhookManagedBy|force.?delete|ServiceAccount' -- \
  operator/internal/controller/tenant_controller.go operator/api/v1alpha1/tenant_types.go; then
  fail 'owner references or out-of-scope lifecycle features exist'
fi
[[ -f docs/architecture/tenant-deletion.md ]] || fail 'deletion architecture document is missing'
printf 'Retain default, UID approval, ownership preflight, ordered cleanup, status, tests, and narrow RBAC passed.\n'
