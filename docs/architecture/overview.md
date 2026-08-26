# Architecture overview

## Product principle

**DEVELOPER DECLARES INTENT. PLATFORM IMPLEMENTS KUBERNETES DETAILS.**

A future request might name team `payments`, environment `production`, resource
profile `medium`, network profile `restricted`, and access profile `standard`.
The developer does not need to supply quota, limit, RBAC, network policy,
namespace, or service account YAML.

## Component flow and current status

```text
Developer                     FUTURE
   |
Next.js portal                FUTURE
   |
Go Platform API               FUTURE
   | validate/authorize
Git desired state + Argo CD   PLANNED
   |
Tenant CR                     IMPLEMENTED (Stage 1 API contract)
   |
Go Tenant operator            IMPLEMENTED (Stage 4 capacity convergence)
   |
Kubernetes runtime resources  Namespace + capacity policy implemented
```

During early operator development, maintainers may apply a Tenant CR with
`kubectl` directly. That is a development path, not the finished developer UX.

## Boundaries

- The portal captures high-level intent and consumes Platform API contracts. It
  never holds cluster administrator credentials.
- The Platform API owns Tenant intent and lifecycle, not ten independent calls
  that create low-level resources. Expected lifecycle endpoints include
  `POST/GET /api/v1/tenants`, `GET/DELETE /api/v1/tenants/{name}`, plus read-only
  profile discovery endpoints.
- Git is the eventual audited production write path; Argo CD applies Tenant CRs.
- The Kubernetes API validates Tenant resources; the operator continuously
  realizes their desired state.

## Tenant API namespace

The architectural placeholder is API group `platform.example.io`, version
`v1alpha1`, kind `Tenant`.

The Stage 1 API group is `platform.example.io`. The Kubebuilder domain
`example.io` and Go module `example.invalid/kubernetes-tenant-platform/operator`
remain conspicuous reserved placeholders that must be replaced deliberately
before public publication; the module path does not determine the API group.

## CRD versus CR

A `CustomResourceDefinition` (CRD) defines that Tenant is a valid Kubernetes API
resource and is installed centrally once. A custom resource (CR) is one Tenant
instance, such as `payments-production`.

```text
Tenant CRD
  +-- payments-dev
  +-- payments-staging
  +-- payments-production
  +-- inventory-production
  `-- search-production
```

The UI will never generate one CRD per tenant. Each accepted request eventually
creates one Tenant CR against the centrally installed CRD.

## Tenant API intent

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
```

The CRD is cluster-scoped. Its scope does not make the manager namespaced; the
controller uses cluster-level observation and Namespace access.
See the [Tenant API reference](tenant-api.md) for required fields, defaults,
mutability, status, and deliberately deferred fields.

## Profiles

- Resource profiles (`small`, `medium`, `large`) translate compiled central
  policy into `ResourceQuota` and `LimitRange`; see
  [Tenant resource policy](resource-policy.md) for the initial values.
- Network profiles (`restricted`, `internal`, `public-api`) may translate to
  default-deny, DNS, same-tenant, platform-ingress, and approved-egress rules.
- Access profiles (`standard`, `read-only`, `elevated-operations`) will map
  authenticated platform groups to RBAC. Developers will not enter arbitrary
  RoleBinding subjects.

## Status and observability

The future CR will expose a phase such as `Provisioning`, `Ready`, `Degraded`, or
`Terminating`, plus Kubernetes-conventional conditions including
`NamespaceReady`, `QuotaReady`, `RBACReady`, and `NetworkReady`. A successful
create response does not imply readiness; the UI reads control-plane status.

The operator will use structured logs, Kubernetes events, controller-runtime
metrics, reconciliation duration/errors, retries or queue depth where available,
and Tenant readiness. This repository does not install Prometheus.

## Reconciliation

If Tenant intent says a ResourceQuota must exist and someone deletes it, the
controller recreates it. In general, `Desired != Actual -> Reconcile -> Actual
converges toward Desired`. Reconciliation must be idempotent; the controller is
not a one-shot provisioning script.

## Deletion

Deleting a Tenant must not immediately and blindly delete its namespace. Stage 8
will design dependencies, cleanup, finalizers, data-loss protection, namespace
termination, and audit evidence before implementing deletion behavior.

## Least-privilege controller permissions

The future operator may need explicit permissions for Namespaces,
ResourceQuotas, LimitRanges, Roles, RoleBindings, ServiceAccounts,
NetworkPolicies, Events, and Tenant status/finalizers. Wildcard API groups,
resources, and verbs are prohibited; exact access will be added with each stage.
