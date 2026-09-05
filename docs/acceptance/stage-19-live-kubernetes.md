# Stage 19 — Live Kubernetes Acceptance

## Purpose and execution

Stage 19 validates the existing Tenant control plane against a real Kubernetes
API, real controller-manager processes, and the real validating webhook. It is
an acceptance stage, not a new feature boundary. Run `make acceptance-live`
from the repository root. The harness creates only an isolated Kind cluster
whose name begins `tenant-platform-stage19`, pins every `kubectl` call to that
context, builds and loads the real operator image, installs cert-manager,
deploys the production manifests, captures bounded diagnostics under
`artifacts/acceptance/stage-19`, and deletes its cluster on exit.

Set `PRESERVE_CLUSTER=true make acceptance-live` to retain a failed cluster for
debugging. Delete it later with
`kind delete cluster --name tenant-platform-stage19`. Evidence directories and
kubeconfigs are ignored by Git; the kubeconfig itself is removed on exit.

The intended reproducible environment is Kind with Docker, Kubernetes v1.34.0
(`kindest/node:v1.34.0`), and cert-manager v1.20.0. No final live environment
has been recorded yet: cluster bootstrap did not complete on the available
host. `make acceptance-live-check` validates harness structure without creating
or contacting a cluster.

The final run is performed manually by selecting the Stage 19 branch in the
**Stage 19 live acceptance** GitHub Actions workflow and choosing **Run
workflow**. The disposable GitHub-hosted Ubuntu job installs Kind v0.33.0,
uses the same Kubernetes node image and `make acceptance-live` entry point,
always uploads `artifacts/acceptance/stage-19`, and deletes only its uniquely
named Stage 19 Kind cluster. It requires no secrets and does not install Argo
CD or other external integrations.

While validation is in progress, the workflow also has a push trigger scoped
only to `stage19-live-acceptance`, because GitHub does not expose a new manual
workflow until it exists on the default branch. Remove or reconsider that
temporary branch trigger before the final Stage 19 merge to `main`.

## Acceptance matrix

| Capability | Result | Evidence |
|------------|--------|----------|
| Disposable cluster startup | FAIL | Kind v1.35 control plane exceeded bootstrap deadlines; Minikube could not download required artifacts |
| CRD installation and controller startup | NOT RUN | blocked by cluster startup |
| Webhook Service, TLS, routing, and admission | NOT RUN | blocked by cluster startup |
| Baseline Tenant reconciliation and status | NOT RUN | blocked by cluster startup |
| Missing resource recreation | NOT RUN | blocked by cluster startup |
| Owned drift repair | NOT RUN | blocked by cluster startup |
| Unrelated metadata preservation | NOT RUN | blocked by cluster startup |
| Foreign ownership rejection and recovery | NOT RUN | blocked by cluster startup |
| Zero-write steady state | NOT RUN | blocked by cluster startup |
| RBAC authorization | NOT RUN | blocked by cluster startup |
| PSA enforcement | NOT RUN | blocked by cluster startup |
| NetworkPolicy object generation | NOT RUN | blocked by cluster startup |
| Packet-level NetworkPolicy enforcement | SKIP | Kind default kindnet does not enforce NetworkPolicy |
| Retain-by-default deletion and replacement UID safety | NOT RUN | blocked by cluster startup |
| Missing/wrong/exact UID destructive approval | NOT RUN | blocked by cluster startup |
| Webhook fail-closed | NOT RUN | blocked by cluster startup |
| Independent controller deletion safety | NOT RUN | blocked by cluster startup |
| Leader election and controlled failover | NOT RUN | blocked by cluster startup |
| Metrics, logs, and probes | NOT RUN | blocked by cluster startup |
| Platform API live Kubernetes reads | SKIP | API is not deployed by this operator-focused harness |
| Full external GitHub to Argo CD flow | SKIP | external systems are not installed; direct apply is not called GitOps validation |
| PostgreSQL durable event store | SKIP | database is not deployed; memory/demo storage is not production evidence |

`NOT RUN` is deliberately not `PASS`: it may be replaced only after a
successful final live run. The machine-readable `results.tsv` is the primary
scenario transcript when the harness reaches the scenario phase.

## Evidence levels and limitations

Implemented means code/manifests exist. Unit tested means fake-client or pure
logic tests ran. Envtest validated means a local API server/etcd was exercised.
Statically validated means source/manifests were inspected without runtime
behavior. Live Kubernetes validated means this Stage 19 harness observed the
behavior on its isolated cluster. A skip is not a pass.

Kind's default CNI does not provide packet-level NetworkPolicy enforcement, so
the harness validates policy objects but explicitly skips connectivity claims.
External GitHub/Argo CD, PostgreSQL, and the separately deployable Platform API
remain explicit skips. No monitoring stack is installed; runtime logs, probes,
Lease state, and direct controller metrics evidence are used where available.
The harness reaches the internal metrics Service through a local port-forward,
trusts the running manager's controller-runtime-generated self-signed
`localhost` certificate, authenticates with a short-lived ServiceAccount token
authorized by the existing metrics-reader role, and retains only representative
controller-runtime reconciliation and Tenant mutation metric lines.

## Failure diagnostics and cleanup

On every exit the harness captures Tenant YAML, managed resources, manager
Pods/services/endpoints, bounded manager logs, admission configuration, events,
Lease state, and Kubernetes version. It then deletes only the exact cluster it
created unless `PRESERVE_CLUSTER=true`. It never selects or deletes an existing
cluster and refuses cluster names outside the Stage 19 prefix.

## Bugs found and fixes

No platform bug was reached. The final local preflight conclusively identified
severe Docker Desktop/WSL storage latency: Docker info, inspect, and stats timed
out; a 16 MiB `fdatasync` write took about 16.7 seconds; host I/O wait was
31–47%; and load averages reached about 14.85 / 9.98 / 8.82. Memory and disk
capacity were available, and no Tenant Platform code was exercised. Local Kind
will not be retried; final evidence will come from the manual GitHub-hosted
Ubuntu workflow.

Two earlier Kubernetes v1.35 Kind attempts failed during control-plane
bootstrap before an API became available; retained-node
diagnostics showed the nested container runtime eventually became healthy but
after Kind's preparation/start deadlines. A Minikube fallback using both
`cri-dockerd` and containerd also failed before API startup: the former timed
out on its CRI socket, while the latter could not complete downloads because
`registry.k8s.io` and `dl.k8s.io` were unreachable. All dedicated Kind nodes and
the `tenant-platform-stage19` Minikube profile were removed. These are host and
network environment blockers, not evidence about the Tenant platform.
