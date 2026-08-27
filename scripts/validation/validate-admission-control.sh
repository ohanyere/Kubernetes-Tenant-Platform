#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'admission control validation error: %s\n' "$*" >&2; exit 1; }

webhook=operator/internal/webhook/v1alpha1/tenant_webhook.go
manifest=operator/config/webhook/manifests.yaml
service=operator/config/webhook/service.yaml
helper=operator/internal/lifecycle/deletion_approval.go
controller=operator/internal/controller/tenant_controller.go
crd=operator/config/crd/bases/platform.example.io_tenants.yaml
role=operator/config/rbac/role.yaml

[[ -f "$webhook" && -f "$manifest" && -f "$service" ]] || fail 'webhook source or manifests are missing'
[[ "$(grep -c '^kind: ValidatingWebhookConfiguration$' "$manifest")" -eq 1 ]] || fail 'expected exactly one validating configuration'
if find operator/config -type f -name '*.yaml' -exec grep -l '^kind: MutatingWebhookConfiguration$' {} + | grep -q .; then
  fail 'mutating webhook configuration exists'
fi
if git grep -n 'CustomDefaulter' -- operator ':!operator/AGENTS.md'; then fail 'CustomDefaulter exists'; fi

grep -q 'operations:' "$manifest" || fail 'webhook operations are missing'
[[ "$(grep -c '^    - DELETE$' "$manifest")" -eq 1 ]] || fail 'webhook must match DELETE exactly once'
if grep -Eq '^    - (CREATE|UPDATE|CONNECT|\*)$' "$manifest"; then fail 'webhook matches forbidden operation'; fi
grep -A3 'apiGroups:' "$manifest" | grep -q 'platform.example.io' || fail 'wrong API group'
grep -A3 'apiVersions:' "$manifest" | grep -q 'v1alpha1' || fail 'wrong API version'
grep -A3 'resources:' "$manifest" | grep -q -- '- tenants' || fail 'wrong resource'
grep -q 'failurePolicy: Fail' "$manifest" || fail 'webhook must fail closed'
grep -q 'sideEffects: None' "$manifest" || fail 'webhook must declare no side effects'
grep -q 'timeoutSeconds: 5' "$manifest" || fail 'webhook timeout must be five seconds'
grep -A2 'admissionReviewVersions:' "$manifest" | grep -q -- '- v1' || fail 'AdmissionReview v1 is required'
grep -q 'matchPolicy: Equivalent' "$manifest" || fail 'Equivalent match policy is required'
if grep -Eq '^    - \*$|^    - "\*"$' "$manifest"; then fail 'wildcard webhook matching exists'; fi

grep -q 'type: ClusterIP' "$service" || fail 'webhook Service must be ClusterIP'
grep -q 'targetPort: 9443' "$service" || fail 'webhook Service does not target TLS port 9443'
grep -q 'secretName: webhook-server-cert' operator/config/default/manager_webhook_patch.yaml || fail 'manager TLS Secret mount is missing'
grep -q 'kind: Certificate' operator/config/certmanager/certificate-webhook.yaml || fail 'webhook Certificate is missing'
grep -q 'cert-manager.io/inject-ca-from' operator/config/default/kustomization.yaml || fail 'CA injection wiring is missing'

grep -q 'DestructiveDeletionApproved' "$helper" || fail 'shared approval helper is missing'
grep -q 'lifecycle.DestructiveDeletionApproved(tenant)' "$controller" || fail 'controller defense-in-depth check is missing'
grep -q 'lifecycle.DestructiveDeletionApproved(obj)' "$webhook" || fail 'webhook does not share approval semantics'
if grep -Eq 'client\.|APIReader|\.Get\(|\.Create\(|\.Patch\(|\.Update\(|\.Delete\(' "$webhook"; then fail 'validator performs Kubernetes client operations'; fi

for value in small restricted standard retain; do
  grep -q "default: $value" "$crd" || fail "CRD default $value is missing"
done
grep -q 'rule: self == oldSelf' "$crd" || fail 'CEL immutability is missing'
if ! git diff --quiet HEAD -- operator/api/v1alpha1/tenant_types.go; then fail 'Tenant API fields changed in Stage 10'; fi
if grep -Eq 'admissionregistration.k8s.io' "$role"; then fail 'manager has dynamic webhook-registration RBAC'; fi
if grep -Eq 'cert-manager.io' "$role"; then fail 'manager has cert-manager RBAC'; fi
if git diff HEAD -- . | grep -Eq 'PodSecurity|Kyverno|Gatekeeper|OpenPolicyAgent|secrets policy'; then fail 'Stage 11 work is present'; fi

printf 'DELETE-only Tenant admission, pure validation, TLS manifests, CRD ownership, and RBAC boundaries passed.\n'
