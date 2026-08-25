# ADR-0005: Portal, API, and operator separation

## Status

Accepted

## Context

Browser UX, developer authorization, desired-state delivery, and Kubernetes
reconciliation have different security boundaries and scaling concerns.

## Decision

Use a Next.js/TypeScript portal, a Go Platform API, and a Go Kubernetes operator
as separate components. The UI calls the Platform API; only the Kubernetes
control plane reconciles runtime resources.

## Consequences

No kubeconfig reaches the browser, and the operator remains Kubernetes-native.
API contracts and asynchronous status must be designed across components.

