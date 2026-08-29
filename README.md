# Kubernetes Tenant Platform

A self-service Kubernetes multi-tenancy control plane that converts high-level
developer intent into governed Kubernetes tenant resources through a custom API
and reconciliation controller.

## Problem

Kubernetes tenancy usually exposes developers to namespace, quota, networking,
and RBAC details. This platform will offer a stable `Tenant` abstraction while
central policy and an idempotent operator implement those details consistently.

## Architecture

The mature request path is:

```text
Developer -> Next.js portal -> Go Platform API -> Git change / Pull Request
          -> Argo CD -> Tenant custom resource -> HA Go operator
          -> Kubernetes resources
```

The HA operator, Tenant API, Platform API, and developer portal exist today. See
[the architecture overview](docs/architecture/overview.md) for component status
and boundaries.

## Developer experience

**Developer declares intent. Platform implements Kubernetes details.** A
developer selects an owner, environment, and governed resource, network, and
access profiles. They do not author `Namespace`, `ResourceQuota`, `LimitRange`,
`RoleBinding`, `NetworkPolicy`, or `ServiceAccount` YAML.

### Run the infrastructure-free local demo

```sh
cd apps/web
npm ci
npm run dev:mock
```

Open <http://localhost:3000>. The demo uses deterministic simulated platform
state and requires no Platform API, Kubernetes, GitHub, Argo CD, PostgreSQL, or
cloud credentials. See [local demo](docs/development/local-demo.md).

## Why an operator

Tenant provisioning is continuous reconciliation, not a one-shot script. When
actual cluster state drifts from declared Tenant intent, the controller will
converge it back to the desired state and report status using Kubernetes
conditions.

## Repository structure

```text
operator/            Kubernetes-native Go control plane
apps/platform-api/   Developer-facing Go API
apps/web/            Next.js portal with HTTP and test mock adapters
gitops/              Argo CD, governance, and Tenant repository contract
platform/            Future central profiles and integrations
docs/                Architecture, ADR, product, and roadmap records
scripts/validation/  Deterministic repository checks
tests/               Future cross-component and acceptance tests
```

## Current status

| Capability | Status |
| --- | --- |
| Stages 0–14 | **COMPLETE** |
| Tenant API | **IMPLEMENTED** |
| Tenant controller | **IMPLEMENTED** |
| Developer portal | **IMPLEMENTED** |
| Platform API | **IMPLEMENTED** |
| Operator HA | **IMPLEMENTED (STATIC VALIDATION)** |
| Tenant GitOps | **IMPLEMENTED (OFFLINE VALIDATION)** |
| Stage 15 — Go Platform API | **SATISFIED EARLY (STAGE 12.6)** |
| Stage 16 — Next.js Developer Portal | **SATISFIED EARLY (STAGES 12.5/12.6)** |
| Stage 17 — Durable Audit and Platform Events | **COMPLETE** |
| Stage 18 — Failure Injection, Resilience & Infrastructure-Free Demo | **COMPLETE** |

Stages 1–14 implement the cluster-scoped Tenant API; reconciliation of its
Namespace, capacity, group access, and network isolation; status and guarded
deletion; admission and security hardening; controller observability; the
developer portal and Platform API; and Lease-serialized three-replica manager
deployment; and the GitHub/Argo CD GitOps desired-state path. Live GitHub, Argo
CD, and HA validation remain future work. See the
[Tenant API reference](docs/architecture/tenant-api.md) and
[developer portal architecture](docs/architecture/developer-portal.md).

## Roadmap

Work proceeds in deliberately separated stages. Stage 18 deterministic
resilience and demo work is complete; Stage 19 live Kubernetes acceptance has
not started.
See [the roadmap](docs/roadmap.md).

## Local prerequisites

- Go 1.25.3 or newer within the Go 1.25 line (host: 1.25.5)
- Kubebuilder 4.13.1
- Git, Make, Docker, and kubectl

Run `make help`, then `make validate` and `make test`.

## Evidence status

Repository validation and envtest cover the API and controller contracts,
including defaulting, validation, reconciliation, deletion, security,
observability, and static HA behavior. Portal/API tests validate the developer
workflow boundary. Live failover, multi-node, networking, and end-to-end cluster
claims remain deferred to the later acceptance stages.
