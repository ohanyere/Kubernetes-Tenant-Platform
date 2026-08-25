# Testing strategy

The platform will use layered tests:

1. Unit tests for deterministic policy and mapping logic.
2. API defaulting and validation tests once the API exists.
3. `envtest` controller tests against real API server and etcd binaries.
4. Reconciliation tests, including repeated reconciliation and drift recovery.
5. Finalizer and deletion-lifecycle tests.
6. Failure injection for transient API, dependency, and cleanup failures.
7. Kind or other isolated live-cluster acceptance tests.
8. Eventual end-to-end tests spanning portal, API, GitOps, and operator.

Controller logic must not depend on access to a production cluster for feedback.
Kubebuilder's generated envtest and e2e foundations are preserved in `operator/`.

