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
Developer -> Next.js portal -> Go Platform API -> Git -> Argo CD
          -> Tenant custom resource -> Go operator -> Kubernetes resources
```

The operator, Tenant API, and mock-backed developer portal exist today. See
[the architecture overview](docs/architecture/overview.md) for component status
and boundaries.

## Developer experience

**Developer declares intent. Platform implements Kubernetes details.** A
developer selects an owner, environment, and governed resource, network, and
access profiles. They do not author `Namespace`, `ResourceQuota`, `LimitRange`,
`RoleBinding`, `NetworkPolicy`, or `ServiceAccount` YAML.

## Why an operator

Tenant provisioning is continuous reconciliation, not a one-shot script. When
actual cluster state drifts from declared Tenant intent, the controller will
converge it back to the desired state and report status using Kubernetes
conditions.

## Repository structure

```text
operator/            Kubernetes-native Go control plane
apps/platform-api/   Future developer-facing Go API
apps/web/            Next.js and TypeScript portal with a mock adapter
gitops/              Future Tenant desired-state declarations
platform/            Future central profiles and integrations
docs/                Architecture, ADR, product, and roadmap records
scripts/validation/  Deterministic repository checks
tests/               Future cross-component and acceptance tests
```

## Current status

| Capability | Status |
| --- | --- |
| Stages 0–12 | **COMPLETE** |
| Tenant API | **IMPLEMENTED** |
| Tenant controller | **IMPLEMENTED** |
| Stage 12.5 portal | **IMPLEMENTED (MOCK-BACKED)** |
| Platform API | **PLANNED** |

Stages 1–12 implement the cluster-scoped Tenant API; reconciliation of its
Namespace, capacity, group access, and network isolation; status and guarded
deletion; admission and security hardening; and controller observability. The
Stage 12.5 portal provides the developer workflows through deterministic mock
data and a typed client boundary. It does not yet include the Go Platform API,
GitOps write path, or live cluster integration. See the
[Tenant API reference](docs/architecture/tenant-api.md) and
[developer portal architecture](docs/architecture/developer-portal.md).

## Roadmap

Work proceeds in deliberately separated stages. Stage 13 adds leader election
and high availability. See [the roadmap](docs/roadmap.md).

## Local prerequisites

- Go 1.25.3 or newer within the Go 1.25 line (host: 1.25.5)
- Kubebuilder 4.13.1
- Git, Make, Docker, and kubectl

Run `make help`, then `make validate` and `make test`.

## Evidence status

Repository validation and envtest cover the API and controller contracts,
including defaulting, validation, reconciliation, deletion, security, and
observability behavior. Portal tests validate the mock-backed user workflows
and typed client boundary. Live multi-node, networking, and end-to-end cluster
claims remain deferred to the later acceptance stages.
