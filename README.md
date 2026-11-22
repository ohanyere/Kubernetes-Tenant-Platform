# Kubernetes Tenant Platform

**A self-service, policy-driven Kubernetes tenancy control plane built around a cluster-scoped `Tenant` API and an idempotent Go reconciliation controller.**

[![CI](https://github.com/ohanyere/Kubernetes-Tenant-Platform/actions/workflows/ci.yml/badge.svg)](https://github.com/ohanyere/Kubernetes-Tenant-Platform/actions/workflows/ci.yml)
[![Kubernetes](https://img.shields.io/badge/Kubernetes-Operator-326CE5?logo=kubernetes&logoColor=white)](https://kubernetes.io/docs/concepts/extend-kubernetes/operator/)
[![Go](https://img.shields.io/badge/Go-Controller_%26_API-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Next.js](https://img.shields.io/badge/Next.js-Developer_Portal-000000?logo=nextdotjs&logoColor=white)](https://nextjs.org/)
[![Argo CD](https://img.shields.io/badge/Argo_CD-GitOps-EF7B4D?logo=argo&logoColor=white)](https://argo-cd.readthedocs.io/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-Audit_Events-4169E1?logo=postgresql&logoColor=white)](https://www.postgresql.org/)

[Tenant API](#tenant-api) · [Architecture](#architecture) · [Controller engineering](#controller-engineering) · [Local demo](#infrastructure-free-local-demo) · [Testing](#testing-and-validation) · [Documentation](#documentation)

Kubernetes Tenant Platform lets developers request an environment in terms of an owning team and centrally governed capacity, connectivity, access, and deletion profiles. The platform translates that intent into a Namespace and its baseline policy resources; developers do not need to author quota, RBAC, or network-policy YAML.

> [!IMPORTANT]
> The API, controller, Platform API, portal, and integration contracts are implemented and tested at the levels described below. Reconciliation is exercised with envtest; GitHub/Argo CD integration and operator HA configuration are validated offline—not in a live multi-node deployment. Stage 18 is complete; [Stage 19 live Kubernetes acceptance](docs/acceptance/stage-19-live-kubernetes.md) remains outstanding. This repository does not claim production readiness.

## Tenant API

A `Tenant` is a cluster-scoped `platform.example.io/v1alpha1` custom resource. Developers declare stable intent; the controller owns concrete Kubernetes details and reports the result through status.

```yaml
apiVersion: platform.example.io/v1alpha1
kind: Tenant
metadata:
  name: payments-production
spec:
  owner:
    team: payments
  environment: production
  resourceProfile: medium
  networkProfile: restricted
  accessProfile: standard
  deletionPolicy: retain
```

This example matches the [generated CRD schema](operator/config/crd/bases/platform.example.io_tenants.yaml) and the repository's [sample Tenant](operator/config/samples/platform_v1alpha1_tenant.yaml). `owner.team` and `environment` are required and immutable. The profile fields are mutable; when omitted, the API defaults them to `small`, `restricted`, `standard`, and `retain` respectively. See the [Tenant API reference](docs/architecture/tenant-api.md) for values, validation, mutability, and status semantics.

### Intent-to-resource mapping

| Tenant intent | Controller-owned result |
| --- | --- |
| `metadata.name`, owner, environment | Same-named `Namespace` with ownership, team, environment, and Pod Security labels |
| `resourceProfile` | `ResourceQuota/tenant-capacity` and `LimitRange/tenant-defaults` from compiled central policy |
| `accessProfile` + `owner.team` | `Role/tenant-access` and `RoleBinding/tenant-team-access` for group `tenant-platform:team:<team>` |
| `networkProfile` | Four additive `NetworkPolicy` objects: default deny, DNS, same-Namespace, and profile connectivity |
| `deletionPolicy` | Retain-by-default finalization, or UID-approved and ownership-checked destructive cleanup |

The controller deliberately does **not** create workload `ServiceAccount` objects: the Tenant API does not identify a workload that could safely consume one. Profile definitions and their concrete effects are documented under [resource policy](docs/architecture/resource-policy.md), [access control](docs/architecture/access-control.md), and [network isolation](docs/architecture/network-isolation.md).

## Architecture

```mermaid
flowchart LR
    Dev[Developer] --> Portal[Next.js portal]
    Portal -->|HTTP mode| API[Go Platform API]
    Portal -.->|mock mode: process-local simulation| Demo[DemoPlatformClient]

    API -->|reads runtime state| K8sAPI[Kubernetes API]
    API -->|append audit and lifecycle history| Events[(PostgreSQL event store)]
    API -.->|GitOps mode: branch and pull request| Git[Separate Tenant Git repository]
    Git -.->|offline-validated contract| Argo[Argo CD ApplicationSet]
    Argo -.->|applies Tenant.spec| Tenant[Tenant custom resource]

    K8sAPI --> Tenant
    Tenant --> Controller[Go Tenant controller]
    Controller --> Namespace[Namespace]
    Controller --> Capacity[ResourceQuota + LimitRange]
    Controller --> Access[Role + RoleBinding]
    Controller --> Network[NetworkPolicies]
    Controller -->|status conditions| Tenant
```

The paths have different evidence levels:

- **Implemented runtime path:** once a `Tenant` exists in Kubernetes, the controller watches it and all managed child kinds, converges the Namespace and policy resources, and writes status. The Platform API uses a typed Kubernetes client for runtime reads.
- **Production mutation design, offline validated:** the Platform API's `gitops` mode creates deterministic Git branches and pull requests. The separate desired-state repository layout and fixed three-environment Argo CD `ApplicationSet` are checked by `make gitops-check`; no live GitHub App exchange, pull-request merge, Argo sync, prune, or self-heal has been demonstrated.
- **Development-only direct path:** `TENANT_WRITE_MODE=direct` is accepted only with development authentication. It bypasses GitOps for local integration work and is not the production mutation path.
- **Simulated demo path:** portal mock mode uses deterministic, process-local data behind the same `PlatformClient` interface. It runs no Platform API, controller, cluster, Git provider, Argo CD, or PostgreSQL.

Git owns desired `Tenant.spec`, Kubernetes owns runtime state and `Tenant.status`, the controller owns generated resources, and the event store records history rather than acting as a control plane. See [architecture overview](docs/architecture/overview.md), [Platform API](docs/architecture/platform-api.md), [GitOps](docs/architecture/gitops.md), and [ADRs](docs/adr/README.md).

## Controller engineering

The operator is under [`operator/`](operator/) and uses Kubebuilder/controller-runtime. Its important implementation properties are source-backed:

- **Desired-state convergence:** [`tenant_controller.go`](operator/internal/controller/tenant_controller.go) reads actual state and creates or patches only managed fields that differ. Watches on `Tenant`, `Namespace`, `ResourceQuota`, `LimitRange`, `Role`, `RoleBinding`, and `NetworkPolicy` drive drift repair.
- **Idempotency and ownership:** converged objects produce no Kubernetes writes. Create races refetch after `AlreadyExists`; unmanaged or wrong-UID resources are never adopted; patch conflicts and transient API failures return to controller-runtime.
- **Status conditions:** the controller patches `observedGeneration`, phase, concrete Namespace, and `NamespaceReady`, `CapacityReady`, `AccessReady`, `NetworkReady`, and aggregate `Ready` conditions. Dependency failures leave later capabilities `Unknown` instead of inventing success.
- **Finalizers and guarded deletion:** `platform.example.io/tenant-protection` defaults to retaining managed resources. Destructive deletion requires an approval annotation equal to the current Tenant UID, a fresh uncached ownership preflight, UID-preconditioned child deletion, and Namespace-last cleanup before finalizer removal.
- **Validation and defaulting:** the [Go API type](operator/api/v1alpha1/tenant_types.go) generates enum, DNS-label, default, and CEL immutability rules in the CRD. The [DELETE-only validating webhook](operator/internal/webhook/v1alpha1/tenant_webhook.go) fails closed when destructive approval is absent or stale; it does not claim create/update validation beyond the CRD schema.
- **Leader election and HA configuration:** [`cmd/main.go`](operator/cmd/main.go) uses a `coordination.k8s.io/v1` Lease with controller-runtime defaults. The [manager manifest](operator/config/manager/manager.yaml) enables election across three replicas, and a PodDisruptionBudget plus soft node/zone spreading describe the intended topology. Only the leader reconciles; followers still serve probes, metrics, and the webhook. Live failover and multi-node availability are not yet proven.
- **Errors and retries:** expected not-found races return successfully; API errors and ownership conflicts are returned to controller-runtime's rate-limited queue. There are no nested sleeps or custom retry loops. Namespace deletion is the bounded exception and polls every two seconds while termination completes.
- **Audit and observability:** Kubernetes-conventional status, structured logs, controller-runtime/workqueue metrics, and three bounded custom metric families cover reconciliation failures, managed-resource mutations, and admission rejections. The Platform API separately writes fail-closed mutation audit records and observes lifecycle/GitOps transitions through an append-oriented PostgreSQL event store. It does not record every reconciler retry or ordinary read.

Detailed engineering notes cover [reconciliation hardening](docs/architecture/reconciliation-hardening.md), [status](docs/architecture/tenant-status.md), [deletion](docs/architecture/tenant-deletion.md), [operator HA](docs/architecture/operator-high-availability.md), [observability](docs/architecture/operator-observability.md), and [audit/events](docs/architecture/audit-and-events.md).

## Infrastructure-free local demo

```bash
cd apps/web
npm ci
npm run dev:mock
```

Open <http://localhost:3000>. The UI identifies itself as **Local demo · simulated platform state**. Without Kubernetes or cloud credentials, it can demonstrate Tenant search and detail, profile selection, create/update/retirement flows, readiness and failure explanations, activity history, GitOps-degraded and event-store-degraded states, ownership conflicts, and exact-instance destructive approval. Changes live only in process memory and reset when the development server restarts.

The demo needs no Platform API, GitHub repository or credentials, Argo CD, PostgreSQL, Prometheus, or cloud account. Normal `npm run dev` uses real HTTP mode and never falls back to mock data. See the [local demo guide](docs/development/local-demo.md). No authentic application screenshot is currently stored in this repository.

## Testing and validation

Start with `make help`. The root targets intentionally separate evidence levels:

| Evidence | Command | What it establishes |
| --- | --- | --- |
| Static and configuration validation | `make validate` | CRD/RBAC/manifests, security and HA configuration, Platform API/OpenAPI boundaries, portal contracts/build, GitOps layout, event-store contracts, and Stage 18 resilience invariants |
| Go unit tests | `cd operator && go test ./internal/identity/... ./internal/lifecycle/... ./internal/metrics/... ./internal/profile/... ./internal/security/... ./internal/webhook/...` | Pure policy, identity, lifecycle, metrics, security, and webhook behavior without a cluster |
| Controller envtest | `make test` | Generates manifests/code, formats and vets Go, then runs non-e2e operator packages against the configured Kubernetes 1.35 API server and etcd binaries |
| Platform API tests | `make platform-api-check` | Go tests plus OpenAPI, RBAC, hardened deployment, and browser/infrastructure boundaries |
| Portal tests and build | `make developer-portal-check` | TypeScript typecheck, ESLint, Vitest, and a production Next.js build |
| Simulated resilience | `make resilience-check` | Deterministic dependency-failure, retry/deduplication, mock-mode, and recovery contracts; no live cluster |
| Stage 19 harness structure | `make acceptance-live-check` | Shell/workflow/evidence checks only; it does not contact Kubernetes |
| Live cluster acceptance | `make acceptance-live` | Intended isolated Kind exercise of the real manager, webhook, reconciliation, deletion, metrics, probes, and leader election |

`make acceptance-live` is deliberately **not** part of the completed evidence: the [acceptance record](docs/acceptance/stage-19-live-kubernetes.md) reports that cluster bootstrap did not complete on the available host, so scenarios remain `NOT RUN` rather than `PASS`. Packet-level NetworkPolicy enforcement, external GitHub-to-Argo CD behavior, PostgreSQL production operation, measured failover, scale, and reliability remain outside current test evidence. The operator also retains a Kubebuilder e2e foundation, but it requires an explicitly isolated Kind cluster.

The main [CI workflow](.github/workflows/ci.yml) runs repository validation, Go verification/formatting/vet, generated-artifact checks, and Kubernetes 1.35 envtest on pull requests and `main`. The separate [Stage 19 workflow](.github/workflows/stage19-live-acceptance.yml) is manually dispatchable (and temporarily branch-scoped) and must not be read as completed acceptance merely because the workflow file exists.

## Repository layout

```text
operator/            Tenant CRD, controller, webhook, manifests, and tests
apps/platform-api/   Go HTTP API, GitOps writer, Kubernetes adapter, and event store
apps/web/            Next.js portal with HTTP and explicit demo clients
gitops/              Argo CD templates, governance examples, and repository contract
docs/                Architecture, ADRs, operations, product, acceptance, and roadmap
scripts/             Deterministic validation and isolated acceptance harnesses
tests/               Reserved for future cross-component end-to-end tests
```

## Documentation

- [Architecture index](docs/architecture/overview.md) and [API contract](docs/architecture/platform-api-contract.md)
- [Tenant API](docs/architecture/tenant-api.md) and [generated CRD](operator/config/crd/bases/platform.example.io_tenants.yaml)
- [Platform API OpenAPI document](apps/platform-api/openapi/platform-api-v1.yaml)
- [Architecture decision records](docs/adr/README.md)
- [Validation strategy](docs/architecture/testing.md) and [Stage 19 acceptance instructions](docs/acceptance/stage-19-live-kubernetes.md)
- [Operator runbook](docs/operations/operator-runbook.md) and [security control matrix](docs/security/control-matrix.md)
- [Roadmap](docs/roadmap.md) — Stage 18 complete; Stage 19 live Kubernetes acceptance outstanding
