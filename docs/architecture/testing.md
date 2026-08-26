# Testing strategy

The platform will use layered tests:

1. Unit tests for deterministic policy and mapping logic.
2. API defaulting, validation, CEL transition, scope, and status-subresource
   tests against Kubernetes 1.35 envtest (implemented in Stage 1).
3. `envtest` controller tests against real API server and etcd binaries
   (Tenant watch registration is implemented in Stage 2).
4. Reconciliation tests, including repeated convergence and drift recovery for
   Namespace, ResourceQuota, and LimitRange resources.
5. Finalizer and deletion-lifecycle tests.
6. Failure injection for transient API, dependency, and cleanup failures.
7. Kind or other isolated live-cluster acceptance tests.
8. Eventual end-to-end tests spanning portal, API, GitOps, and operator.

Controller logic must not depend on access to a production cluster for feedback.
Kubebuilder's generated envtest and e2e foundations are preserved in `operator/`.
