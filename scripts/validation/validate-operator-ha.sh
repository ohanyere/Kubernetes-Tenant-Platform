#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail(){ printf 'operator HA validation error: %s\n' "$*" >&2; exit 1; }

main=operator/cmd/main.go
manager=operator/config/manager/manager.yaml
pdb=operator/config/manager/pod-disruption-budget.yaml
lease_role=operator/config/rbac/leader_election_role.yaml
webhook=operator/config/webhook/manifests.yaml
webhook_service=operator/config/webhook/service.yaml

grep -q 'sigs.k8s.io/controller-runtime v0.23.3' operator/go.mod || fail 'controller-runtime version changed'
grep -q 'leaderElectionID.*tenant-controller.platform.example.io' "$main" || fail 'stable leader election ID is missing'
grep -q 'leaderElectionNamespace.*operator-system' "$main" || fail 'leader election namespace is not explicit'
grep -q 'LeaderElectionResourceLock:.*resourcelock.LeasesResourceLock' "$main" || fail 'Lease resource lock is not explicit'
grep -q 'LeaderElection:.*enableLeaderElection' "$main" || fail 'manager leader election option is missing'
grep -q -- '--leader-elect' "$manager" || fail 'deployment does not enable leader election'
if grep -Eq 'LeaderElectionReleaseOnCancel:[[:space:]]*true|LeaseDuration:|RenewDeadline:|RetryPeriod:' "$main"; then fail 'unsafe release or custom election timings were introduced'; fi

grep -q 'apiGroups:' "$lease_role" && grep -q 'coordination.k8s.io' "$lease_role" || fail 'coordination API group is missing'
grep -q 'leases' "$lease_role" || fail 'Lease permission is missing'
for verb in get create update; do grep -q -- "- $verb" "$lease_role" || fail "Lease verb $verb is missing"; done
if grep -Eq '(configmaps|endpoints|deletecollection|impersonate|escalate|bind|\*)|^[[:space:]]*- (list|watch|delete)$' "$lease_role"; then fail 'leader election RBAC is broader than Lease get/create/update plus Events'; fi
lease_block="$(sed -n '/coordination.k8s.io/,/apiGroups:/p' "$lease_role")"
if grep -q -- '- patch' <<<"$lease_block"; then fail 'Lease patch permission is unnecessary'; fi

grep -q 'replicas: 3' "$manager" || fail 'manager replica count is not three'
grep -q 'type: RollingUpdate' "$manager" || fail 'rolling update strategy is missing'
grep -q 'maxUnavailable: 1' "$manager" || fail 'maxUnavailable is not one'
grep -q 'maxSurge: 1' "$manager" || fail 'maxSurge is not one'
grep -q 'terminationGracePeriodSeconds: 40' "$manager" || fail 'termination grace does not cover manager shutdown'
for key in kubernetes.io/hostname topology.kubernetes.io/zone; do grep -q "topologyKey: $key" "$manager" || fail "spread constraint $key is missing"; done
[[ "$(grep -c 'whenUnsatisfiable: ScheduleAnyway' "$manager")" -eq 2 ]] || fail 'spread constraints must remain soft'
grep -q 'minAvailable: 2' "$pdb" || fail 'PDB minAvailable is not two'
for label in 'control-plane: controller-manager' 'app.kubernetes.io/name: operator'; do grep -q "$label" "$pdb" || fail "PDB selector is missing $label"; done

for probe in 'path: /healthz' 'path: /readyz'; do grep -q "$probe" "$manager" || fail "manager probe $probe is missing"; done
for control in 'runAsNonRoot: true' 'type: RuntimeDefault' 'readOnlyRootFilesystem: true' 'allowPrivilegeEscalation: false'; do grep -q "$control" "$manager" || fail "security control $control is missing"; done
grep -A3 'capabilities:' "$manager" | grep -q 'ALL' || fail 'manager does not drop all capabilities'
if grep -Eq 'hostNetwork:|hostPID:|hostIPC:|hostPath:|privileged:[[:space:]]*true' "$manager"; then fail 'manager pod security was weakened'; fi

grep -q 'control-plane: controller-manager' "$webhook_service" || fail 'webhook Service no longer selects manager replicas'
[[ "$(grep -c '^kind: ValidatingWebhookConfiguration$' "$webhook")" -eq 1 ]] || fail 'webhook configuration count changed'
grep -q 'failurePolicy: Fail' "$webhook" || fail 'webhook failure policy changed'
[[ "$(grep -c '^    - DELETE$' "$webhook")" -eq 1 ]] || fail 'webhook is not DELETE-only'
grep -q 'readOnly: true' operator/config/default/manager_webhook_patch.yaml || fail 'shared webhook certificate is not mounted read-only'
grep -q 'secretName: webhook-server-cert' operator/config/certmanager/certificate-webhook.yaml || fail 'shared certificate Secret changed'

if rg -n 'MaxConcurrentReconciles|RateLimiter|QPS:|Burst:' operator/cmd operator/internal/controller; then fail 'controller concurrency tuning was introduced'; fi
if rg -n 'leader|replica|lease' operator/api/v1alpha1/tenant_types.go; then fail 'HA leaked into Tenant intent'; fi

rendered="$(mktemp)"
trap 'rm -f "$rendered"' EXIT
if [[ -x operator/bin/kustomize ]]; then operator/bin/kustomize build operator/config/default >"$rendered"; elif command -v kubectl >/dev/null; then kubectl kustomize operator/config/default >"$rendered"; else fail 'no offline Kustomize renderer is available'; fi
for kind in Deployment PodDisruptionBudget Service Role RoleBinding ValidatingWebhookConfiguration Certificate; do grep -q "kind: $kind" "$rendered" || fail "rendered $kind is missing"; done
grep -q 'replicas: 3' "$rendered" || fail 'rendered Deployment replica count changed'
grep -q 'minAvailable: 2' "$rendered" || fail 'rendered PDB changed'

printf 'Lease election, three-replica topology, PDB, webhook HA, security, and scope boundaries passed.\n'
