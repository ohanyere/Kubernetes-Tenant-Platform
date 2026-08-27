# Tenant API

The platform defines one Kubernetes API: cluster-scoped
`platform.example.io/v1alpha1`, kind `Tenant`. It carries tenancy intent and a
controller-owned status contract implemented through Stage 7.

## Scope and identity

A Tenant is cluster-scoped because it represents a cluster-wide tenancy
boundary. It may eventually cause the operator to create a Namespace, so the
Tenant must not require an arbitrary containing Namespace of its own. CRD scope
and manager watch scope are separate concerns: the manager remains capable of
cluster-level operation because a future controller must watch cluster-scoped
Tenants and manage cluster-scoped Namespaces.

The canonical name is `<team>-<environment>`, such as
`payments-production`. Stage 1 documents but does not enforce that convention;
the hybrid tenancy model may later need dedicated variants, and a future
Platform API should normally generate canonical names.

## Spec contract

| Field | Values and behavior |
| --- | --- |
| `owner.team` | Required, immutable, 1–63 characters, lowercase DNS-label-like identifier |
| `environment` | Required, immutable: `development`, `staging`, or `production` |
| `resourceProfile` | Mutable: `small`, `medium`, or `large`; defaults to `small` |
| `networkProfile` | Mutable: `restricted`, `internal`, or `public-api`; defaults to `restricted` |
| `accessProfile` | Mutable: `standard`, `read-only`, or `elevated-operations`; defaults to `standard` |
| `deletionPolicy` | Mutable: `retain` or `delete`; defaults to fail-safe `retain` |

`metadata.name` is immutable under Kubernetes API rules. `owner.team` and
`environment` use CRD CEL transition validation because changing either would
redefine ownership or lifecycle/security identity. Profile fields remain
mutable so policy can evolve with a Tenant. All `status` fields are
controller-owned.

The defaults are deliberate API safety choices:

- `resourceProfile=small` starts unintentional allocation conservatively.
- `networkProfile=restricted` makes connectivity fail closed.
- `accessProfile=standard` avoids defaulting ordinary access to elevated
  privileges.
- `deletionPolicy=retain` prevents accidental Tenant deletion from silently
  destroying its Namespace.

These names do not define numeric or runtime policy. Stage 4 owns the mapping
from resource profiles to `ResourceQuota` and `LimitRange`, allowing policy to
change without changing the Tenant API.

This minimal object is valid, and the API server supplies all profiles plus the
retain deletion policy:

```yaml
apiVersion: platform.example.io/v1alpha1
kind: Tenant
metadata:
  name: payments-production
spec:
  owner:
    team: payments
  environment: production
```

## Deliberately absent fields

`spec.namespaceName` is absent because a developer requests a Tenant, not its
low-level Kubernetes implementation name. The platform derives that name and
reports the concrete result in `status.namespace`.

`project` and `workloads` are also absent. A team/environment Tenant such as
`payments-production` may eventually host `payment-api`, `refund-worker`, and
`fraud-service`. Membership belongs in a later service, catalog, or binding
abstraction; repository structure is not tenancy identity.

The spec likewise contains no quota numbers, policy YAML, RBAC subjects,
service-account lists, cost center, observability, database, or secret
configuration.

## Status contract

| Field | Meaning |
| --- | --- |
| `observedGeneration` | Latest `metadata.generation` processed by a future controller |
| `phase` | Lifecycle summary: `Pending`, `Provisioning`, `Ready`, `Degraded`, or `Terminating` |
| `namespace` | Concrete associated Namespace, as output only |
| `conditions` | Detailed reconciliation facts using `metav1.Condition` |

Conditions use Kubernetes list-map semantics keyed by `type`. The contract is
`NamespaceReady`, `CapacityReady`, `AccessReady`, `NetworkReady`, and `Ready`.
These describe platform capabilities rather than individual children: Capacity
covers quota and limits, while Access covers the Role and RoleBinding. Stage 7
owns these observations and patches `/status` separately from spec writes.
Developers never submit controller-owned status through self service. See
[Tenant status](tenant-status.md) for dependency and generation semantics.

## API evolution

`v1alpha1` means this API is intentionally early and may evolve, not that it is
careless. Naming, ownership, mutability, defaults, status, and deletion
semantics are durable design concerns even in alpha. Changes must be deliberate.

Expected maturity is `v1alpha1` to `v1beta1` to `v1`. Additional served
versions may eventually require conversion, storage-version migration, and
backward-compatibility policy. Stage 1 implements no second version and no
webhook.

## CRD and CRs

[`platform.example.io_tenants.yaml`](../../operator/config/crd/bases/platform.example.io_tenants.yaml)
defines the Tenant kind once. `Tenant/payments-production`,
`Tenant/inventory-development`, and `Tenant/platform-staging` are custom
resources—instances of that single CRD, not separate CRDs.
