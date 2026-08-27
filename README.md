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

The operator scaffold and Tenant API contract exist today. See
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
operator/            Kubernetes-native Go control plane (scaffolded)
apps/platform-api/   Future developer-facing Go API
apps/web/            Future Next.js and TypeScript portal
gitops/              Future Tenant desired-state declarations
platform/            Future central profiles and integrations
docs/                Architecture, ADR, product, and roadmap records
scripts/validation/  Deterministic repository checks
tests/               Future cross-component and acceptance tests
```

## Current status

| Capability | Status |
| --- | --- |
| Stage 0 | **COMPLETE** |
| Tenant API | **IMPLEMENTED** |
| Tenant controller (Stages 2–7) | **IMPLEMENTED** |
| Portal | **PLANNED** |
| Platform API | **PLANNED** |

Stages 1–7 add the cluster-scoped Tenant API and reconcile its Namespace,
capacity, group access, network isolation, and capability-oriented status.
Stage 8 adds guarded retain-by-default deletion. There is still no portal or
Platform API implementation.
See the [Tenant API reference](docs/architecture/tenant-api.md).

## Roadmap

Work proceeds in deliberately separated stages. Stage 9 will harden drift and
idempotency behavior. See [the roadmap](docs/roadmap.md).

## Local prerequisites

- Go 1.25.3 or newer within the Go 1.25 line (host: 1.25.5)
- Kubebuilder 4.13.1
- Git, Make, Docker, and kubectl

Run `make help`, then `make validate` and `make test`.

## Evidence status

Repository validation proves the Stage 0 boundaries and generated Tenant API
contract. Envtest proves defaulting, validation, transition rules, cluster
scope, and status-subresource behavior against a local API server and etcd. It
does not claim reconciliation or user-facing functionality.
