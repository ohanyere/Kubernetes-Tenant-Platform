# ADR-0001: Monorepo boundaries

## Status

Accepted

## Context

The product will span Kubernetes reconciliation, a user-facing API, a portal,
GitOps state, and central configuration with distinct build and trust concerns.

## Decision

Use one repository with `operator/`, `apps/platform-api/`, `apps/web/`, `gitops/`,
and `platform/` as explicit ownership boundaries. Kubebuilder conventions remain
inside `operator/`.

## Consequences

Cross-component evolution is visible in one history, while builds and privileges
stay separated. Root automation delegates instead of duplicating component logic.

