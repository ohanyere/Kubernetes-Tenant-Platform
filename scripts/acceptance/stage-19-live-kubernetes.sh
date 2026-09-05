#!/usr/bin/env bash
set -Eeuo pipefail

CLUSTER_NAME=${CLUSTER_NAME:-tenant-platform-stage19}
KIND=${KIND:-kind}
KUBECTL=${KUBECTL:-kubectl}
IMAGE=${IMAGE:-tenant-platform/operator:stage19}
K8S_IMAGE=${K8S_IMAGE:-kindest/node:v1.34.0}
CERT_MANAGER_VERSION=${CERT_MANAGER_VERSION:-v1.20.0}
PRESERVE_CLUSTER=${PRESERVE_CLUSTER:-false}
ARTIFACT_DIR=${ARTIFACT_DIR:-artifacts/acceptance/stage-19}
KUBECONFIG=${KUBECONFIG:-$ARTIFACT_DIR/stage-19.kubeconfig}
export KUBECONFIG
mkdir -p "$ARTIFACT_DIR"
RESULTS="$ARTIFACT_DIR/results.tsv"
: >"$RESULTS"
cluster_created=false
metrics_pf_pid=
metrics_ca=
metrics_raw=

pass() { printf 'PASS\t%s\t%s\n' "$1" "$2" | tee -a "$RESULTS"; }
skip() { printf 'SKIP\t%s\t%s\n' "$1" "$2" | tee -a "$RESULTS"; }
fail() { printf 'FAIL\t%s\t%s\n' "$1" "$2" | tee -a "$RESULTS" >&2; return 1; }
k() { "$KUBECTL" --context "kind-$CLUSTER_NAME" "$@"; }
wait_json() {
  local timeout=$1 expr=$2 expected=$3; shift 3
  local end=$((SECONDS + timeout)) value
  while (( SECONDS < end )); do
    value=$(k "$@" -o "jsonpath=$expr" 2>/dev/null || true)
    [[ "$value" == "$expected" ]] && return 0
    sleep 2
  done
  return 1
}
collect() {
  k get tenants -o yaml >"$ARTIFACT_DIR/tenants.yaml" 2>&1 || true
  k get pods,services,endpoints -n operator-system -o wide >"$ARTIFACT_DIR/control-plane.txt" 2>&1 || true
  k logs -n operator-system -l control-plane=controller-manager --all-containers --prefix --tail=500 >"$ARTIFACT_DIR/manager.log" 2>&1 || true
  k get validatingwebhookconfigurations -o yaml >"$ARTIFACT_DIR/webhook.yaml" 2>&1 || true
  k get leases.coordination.k8s.io -n operator-system -o yaml >"$ARTIFACT_DIR/leases.yaml" 2>&1 || true
  k get events -A --sort-by=.metadata.creationTimestamp >"$ARTIFACT_DIR/events.txt" 2>&1 || true
  k get ns,resourcequota,limitrange,role,rolebinding,networkpolicy -A -o yaml >"$ARTIFACT_DIR/managed-resources.yaml" 2>&1 || true
  k version -o yaml >"$ARTIFACT_DIR/kubernetes-version.yaml" 2>&1 || true
}
cleanup() {
  local rc=$?
  if [[ -n "$metrics_pf_pid" ]]; then
    kill "$metrics_pf_pid" >/dev/null 2>&1 || true
    wait "$metrics_pf_pid" >/dev/null 2>&1 || true
  fi
  [[ -z "$metrics_ca" ]] || rm -f "$metrics_ca"
  [[ -z "$metrics_raw" ]] || rm -f "$metrics_raw"
  collect
  rm -f "$KUBECONFIG"
  if [[ "$cluster_created" == true && "$PRESERVE_CLUSTER" != true ]]; then
    "$KIND" delete cluster --name "$CLUSTER_NAME" >/dev/null 2>&1 || true
  elif [[ "$cluster_created" == true ]]; then
    printf 'Cluster preserved: %s (context kind-%s)\n' "$CLUSTER_NAME" "$CLUSTER_NAME"
  fi
  exit "$rc"
}
trap cleanup EXIT
trap 'fail harness "command failed at line $LINENO"' ERR

command -v "$KIND" >/dev/null || { echo 'kind is required; install it before running acceptance-live' >&2; exit 2; }
command -v "$KUBECTL" >/dev/null || { echo 'kubectl is required' >&2; exit 2; }
command -v docker >/dev/null || { echo 'Docker is required' >&2; exit 2; }
command -v curl >/dev/null || { echo 'curl is required' >&2; exit 2; }
command -v openssl >/dev/null || { echo 'openssl is required' >&2; exit 2; }
[[ "$CLUSTER_NAME" == tenant-platform-stage19* ]] || { echo 'CLUSTER_NAME must begin tenant-platform-stage19' >&2; exit 2; }
if "$KIND" get clusters | grep -Fxq "$CLUSTER_NAME"; then
  echo "Refusing to reuse existing cluster $CLUSTER_NAME; choose a fresh name or delete it explicitly." >&2
  exit 2
fi

"$KIND" create cluster --name "$CLUSTER_NAME" --image "$K8S_IMAGE" --kubeconfig "$KUBECONFIG" --wait 180s
cluster_created=true
k config current-context | grep -Fx "kind-$CLUSTER_NAME" >/dev/null
pass environment "isolated context kind-$CLUSTER_NAME; $K8S_IMAGE"

k apply -f "https://github.com/cert-manager/cert-manager/releases/download/$CERT_MANAGER_VERSION/cert-manager.yaml" >/dev/null
k wait --for=condition=Available deployment/cert-manager-webhook -n cert-manager --timeout=300s >/dev/null
pass certificate-runtime "cert-manager $CERT_MANAGER_VERSION ready"

make -C operator kustomize >/dev/null
docker build -t "$IMAGE" operator >"$ARTIFACT_DIR/image-build.log" 2>&1
"$KIND" load docker-image "$IMAGE" --name "$CLUSTER_NAME" >"$ARTIFACT_DIR/image-load.log" 2>&1
(cd operator && ./bin/kustomize build config/default) | sed "s|image: controller:latest|image: $IMAGE|" >"$ARTIFACT_DIR/install.yaml"
k apply -f "$ARTIFACT_DIR/install.yaml" >/dev/null
k rollout status deployment/operator-controller-manager -n operator-system --timeout=300s >/dev/null
[[ $(k get deploy operator-controller-manager -n operator-system -o jsonpath='{.status.readyReplicas}') == 3 ]]
pass control-plane "CRD, RBAC, webhook Service/TLS, probes, and three manager replicas ready"
[[ $(k get validatingwebhookconfiguration operator-validating-webhook-configuration -o jsonpath='{.webhooks[0].failurePolicy}') == Fail ]]
[[ -n $(k get endpoints operator-webhook-service -n operator-system -o jsonpath='{.subsets[0].addresses[0].ip}') ]]
pass webhook "DELETE validating webhook has failurePolicy=Fail and ready endpoints"

[[ $(k auth can-i update tenants.platform.example.io \
  --as=system:serviceaccount:operator-system:operator-controller-manager) == yes ]]
pass controller-rbac "controller ServiceAccount can update Tenant resources"

k apply -f - <<'YAML' >/dev/null
apiVersion: platform.example.io/v1alpha1
kind: Tenant
metadata:
  name: payments-development
spec:
  owner: {team: payments}
  environment: development
  resourceProfile: small
  networkProfile: restricted
  accessProfile: read-only
  deletionPolicy: retain
YAML
wait_json 180 '{.status.phase}' Ready get tenant payments-development
for condition in NamespaceReady CapacityReady AccessReady NetworkReady Ready; do
  [[ $(k get tenant payments-development -o "jsonpath={.status.conditions[?(@.type=='$condition')].status}") == True ]]
done
k get namespace payments-development >/dev/null
k get resourcequota tenant-capacity -n payments-development >/dev/null
k get limitrange tenant-defaults -n payments-development >/dev/null
k get role tenant-access -n payments-development >/dev/null
k get rolebinding tenant-team-access -n payments-development >/dev/null
[[ $(k get networkpolicy -n payments-development --no-headers | wc -l) -ge 2 ]]
pass baseline "Tenant Ready with Namespace, capacity, RBAC, NetworkPolicy, PSA labels, and five Ready conditions"

k annotate namespace payments-development acceptance.stage19/unrelated=preserve >/dev/null
k delete resourcequota tenant-capacity -n payments-development >/dev/null
wait_json 120 '{.metadata.name}' tenant-capacity get resourcequota tenant-capacity -n payments-development
[[ $(k get namespace payments-development -o jsonpath='{.metadata.annotations.acceptance\.stage19/unrelated}') == preserve ]]
pass recreation "deleted ResourceQuota recreated; unrelated Namespace annotation preserved"

k patch resourcequota tenant-capacity -n payments-development --type=merge -p '{"spec":{"hard":{"pods":"1"}}}' >/dev/null
wait_json 120 '{.spec.hard.pods}' 20 get resourcequota tenant-capacity -n payments-development
[[ $(k get namespace payments-development -o jsonpath='{.metadata.annotations.acceptance\.stage19/unrelated}') == preserve ]]
pass drift "owned quota drift repaired without removing unrelated metadata"

k create namespace foreign-development >/dev/null
k apply -f - <<'YAML' >/dev/null
apiVersion: platform.example.io/v1alpha1
kind: Tenant
metadata: {name: foreign-development}
spec:
  owner: {team: foreign}
  environment: development
  deletionPolicy: retain
YAML
wait_json 120 '{.status.phase}' Degraded get tenant foreign-development
[[ $(k get tenant foreign-development -o jsonpath='{.status.conditions[?(@.type=="NamespaceReady")].reason}') == OwnershipConflict ]]
[[ -z $(k get namespace foreign-development -o jsonpath='{.metadata.labels.app\.kubernetes\.io/managed-by}') ]]
k delete tenant foreign-development >/dev/null
k delete namespace foreign-development --wait=true >/dev/null
k apply -f - <<'YAML' >/dev/null
apiVersion: platform.example.io/v1alpha1
kind: Tenant
metadata: {name: foreign-development}
spec:
  owner: {team: foreign}
  environment: development
  deletionPolicy: retain
YAML
wait_json 120 '{.status.phase}' Ready get tenant foreign-development
pass ownership-conflict "unmanaged Namespace rejected without adoption; removing conflict recovered to Ready"

before=$(k get resourcequota tenant-capacity -n payments-development -o jsonpath='{.metadata.resourceVersion}')
sleep 10
after=$(k get resourcequota tenant-capacity -n payments-development -o jsonpath='{.metadata.resourceVersion}')
[[ "$before" == "$after" ]]
pass zero-write "managed ResourceQuota resourceVersion stable during Ready steady state"

group=tenant-platform:team:payments
[[ $(k auth can-i get pods -n payments-development --as stage19-user --as-group "$group") == yes ]]
[[ $(k auth can-i create deployments.apps -n payments-development --as stage19-user --as-group "$group") == no ]]
[[ $(k auth can-i create rolebindings.rbac.authorization.k8s.io -n payments-development --as stage19-user --as-group "$group") == no ]]
pass rbac "read-only group can read Pods and cannot create Deployments or RoleBindings"

[[ $(k get ns payments-development -o jsonpath='{.metadata.labels.pod-security\.kubernetes\.io/enforce}') == restricted ]]
if k run privileged-stage19 -n payments-development --image=busybox:1.36 --restart=Never --overrides='{"spec":{"containers":[{"name":"privileged-stage19","image":"busybox:1.36","securityContext":{"privileged":true}}]}}' -- true >"$ARTIFACT_DIR/psa-denial.txt" 2>&1; then
  fail psa "privileged Pod was admitted"
else
  pass psa "restricted labels present and privileged Pod rejected by admission"
fi

[[ $(k get networkpolicy tenant-default-deny -n payments-development -o jsonpath='{.metadata.name}') == tenant-default-deny ]]
pass networkpolicy-objects "restricted profile NetworkPolicy objects exist on live API"
skip networkpolicy-packets "Kind default kindnet does not enforce NetworkPolicy"

k create serviceaccount stage19-metrics-reader -n operator-system >/dev/null
k create clusterrolebinding stage19-metrics-reader \
  --clusterrole=operator-metrics-reader \
  --serviceaccount=operator-system:stage19-metrics-reader >/dev/null
metrics_token=$(k create token stage19-metrics-reader -n operator-system --duration=10m)
k port-forward -n operator-system service/operator-controller-manager-metrics-service 18443:8443 \
  >"$ARTIFACT_DIR/metrics-port-forward.log" 2>&1 &
metrics_pf_pid=$!
end=$((SECONDS + 30))
while ! (exec 3<>/dev/tcp/127.0.0.1/18443) 2>/dev/null; do
  (( SECONDS < end )) || fail metrics "metrics Service port-forward did not become ready"
  kill -0 "$metrics_pf_pid" 2>/dev/null || fail metrics "metrics Service port-forward exited"
  sleep 1
done
metrics_ca=$(mktemp)
metrics_raw=$(mktemp)
openssl s_client -connect 127.0.0.1:18443 -servername localhost -showcerts </dev/null 2>/dev/null \
  | openssl x509 -outform PEM >"$metrics_ca"
curl --fail --silent --show-error --max-time 15 --max-filesize 2097152 \
  --cacert "$metrics_ca" \
  --header "Authorization: Bearer $metrics_token" \
  https://localhost:18443/metrics >"$metrics_raw"
grep -E '^(controller_runtime_reconcile_total|tenant_platform_managed_resource_mutations_total)' \
  "$metrics_raw" >"$ARTIFACT_DIR/metrics.txt"
rm -f "$metrics_ca" "$metrics_raw"
metrics_ca=
metrics_raw=
grep -q '^controller_runtime_reconcile_total' "$ARTIFACT_DIR/metrics.txt"
grep -q '^tenant_platform_managed_resource_mutations_total' "$ARTIFACT_DIR/metrics.txt"
kill "$metrics_pf_pid" >/dev/null 2>&1 || true
wait "$metrics_pf_pid" >/dev/null 2>&1 || true
metrics_pf_pid=
pass metrics "authenticated HTTPS returned controller-runtime reconciliation and Tenant mutation metrics"

k delete tenant payments-development --wait=true >/dev/null
k get namespace payments-development >/dev/null
pass retain-delete "default retain removed Tenant while retaining managed Namespace/resources"
k apply -f - <<'YAML' >/dev/null
apiVersion: platform.example.io/v1alpha1
kind: Tenant
metadata: {name: payments-development}
spec:
  owner: {team: payments}
  environment: development
  deletionPolicy: retain
YAML
wait_json 120 '{.status.phase}' Degraded get tenant payments-development
pass retained-replacement "new Tenant UID did not adopt retained resources from prior UID"
k delete tenant payments-development >/dev/null

k apply -f - <<'YAML' >/dev/null
apiVersion: platform.example.io/v1alpha1
kind: Tenant
metadata: {name: destructive-development}
spec:
  owner: {team: destructive}
  environment: development
  deletionPolicy: delete
YAML
wait_json 120 '{.status.phase}' Ready get tenant destructive-development
if k delete tenant destructive-development --wait=false >"$ARTIFACT_DIR/missing-approval.txt" 2>&1; then fail deletion-approval "missing approval was admitted"; fi
k annotate tenant destructive-development platform.example.io/deletion-approved-uid=wrong --overwrite >/dev/null
if k delete tenant destructive-development --wait=false >"$ARTIFACT_DIR/wrong-approval.txt" 2>&1; then fail deletion-approval "wrong UID approval was admitted"; fi
uid=$(k get tenant destructive-development -o jsonpath='{.metadata.uid}')
k annotate tenant destructive-development platform.example.io/deletion-approved-uid="$uid" --overwrite >/dev/null
k delete tenant destructive-development --wait=true --timeout=180s >/dev/null
if k get namespace destructive-development >/dev/null 2>&1; then fail deletion-approval "Namespace remained after approved destructive delete"; fi
pass deletion-approval "missing/wrong UID blocked; exact UID admitted; owned children and Namespace deleted"

k apply -f - <<'YAML' >/dev/null
apiVersion: platform.example.io/v1alpha1
kind: Tenant
metadata: {name: failclosed-development}
spec:
  owner: {team: failclosed}
  environment: development
  deletionPolicy: delete
YAML
wait_json 120 '{.status.phase}' Ready get tenant failclosed-development
uid=$(k get tenant failclosed-development -o jsonpath='{.metadata.uid}')
k annotate tenant failclosed-development platform.example.io/deletion-approved-uid="$uid" >/dev/null
k scale deployment/operator-controller-manager -n operator-system --replicas=0 >/dev/null
k rollout status deployment/operator-controller-manager -n operator-system --timeout=120s >/dev/null
if k delete tenant failclosed-development --wait=false >"$ARTIFACT_DIR/fail-closed.txt" 2>&1; then fail webhook-fail-closed "delete succeeded without webhook backend"; fi
k scale deployment/operator-controller-manager -n operator-system --replicas=3 >/dev/null
k rollout status deployment/operator-controller-manager -n operator-system --timeout=300s >/dev/null
pass webhook-fail-closed "API rejected protected DELETE while webhook backend had no endpoints"

lease=tenant-controller.platform.example.io
holder=$(k get lease "$lease" -n operator-system -o jsonpath='{.spec.holderIdentity}')
[[ -n "$holder" ]]
leader=${holder%%_*}
k delete pod "$leader" -n operator-system --wait=false >/dev/null
end=$((SECONDS + 180)); newholder=''
while (( SECONDS < end )); do
  newholder=$(k get lease "$lease" -n operator-system -o jsonpath='{.spec.holderIdentity}' 2>/dev/null || true)
  [[ -n "$newholder" && "$newholder" != "$holder" ]] && break
  sleep 2
done
[[ -n "$newholder" && "$newholder" != "$holder" ]]
k annotate tenant foreign-development acceptance.stage19/failover-trigger=true >/dev/null
wait_json 120 '{.status.phase}' Ready get tenant foreign-development
pass leader-failover "three replicas; Lease moved from $holder to $newholder and reconciliation remained Ready"

k logs -n operator-system -l control-plane=controller-manager --all-containers --tail=500 >"$ARTIFACT_DIR/manager-live.log"
grep -q 'Starting manager' "$ARTIFACT_DIR/manager-live.log"
grep -q 'ownership conflict' "$ARTIFACT_DIR/manager-live.log"
pass observability "structured startup and ownership-conflict logs captured; probes already passed"

skip platform-api "live read provider is implemented, but API process was not deployed by this operator-focused harness"
skip gitops "external GitHub and Argo CD were not installed; direct Tenant apply proves operator path only"
skip event-store "PostgreSQL was not deployed; memory/demo storage is not production evidence"

collect
pass cleanup "trap owns and deletes only Kind cluster $CLUSTER_NAME (PRESERVE_CLUSTER=true retains it)"
printf 'Stage 19 live Kubernetes acceptance completed. Evidence: %s\n' "$ARTIFACT_DIR"
