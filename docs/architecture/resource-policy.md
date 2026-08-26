# Tenant resource policy

## Profiles are the public abstraction

Developers select `small`, `medium`, or `large` through
`Tenant.spec.resourceProfile`. They do not maintain raw CPU, memory, pod-count,
or container-default fields. The platform team owns what each profile means,
and the operator makes Kubernetes state match that central definition.

The initial compiled, version-controlled policies are:

| Profile | Requests CPU | Requests memory | Limits CPU | Limits memory | Pods | Default request | Default limit |
| --- | ---: | ---: | ---: | ---: | ---: | --- | --- |
| small | 2 | 4Gi | 4 | 8Gi | 20 | 100m / 128Mi | 500m / 512Mi |
| medium | 8 | 16Gi | 16 | 32Gi | 75 | 250m / 256Mi | 1 CPU / 1Gi |
| large | 24 | 48Gi | 48 | 96Gi | 200 | 500m / 512Mi | 2 CPU / 2Gi |

These are portfolio foundation defaults, not universal production sizing.
Appropriate values depend on cluster size, workload density, service behavior,
autoscaling, cost targets, and organizational policy.

Policy values are not API-versioned data. If the platform later changes medium
from 8 to 10 request CPUs, the public intent remains `medium`; all matching
Tenants can converge after a controller rollout without an API version change
or edits to every Tenant. A dynamic ConfigMap or database policy engine is not
needed at this stage.

## Kubernetes resources

Each managed Namespace receives two deterministic objects:

```text
ResourceQuota/tenant-capacity
LimitRange/tenant-defaults
```

ResourceQuota answers “how much may this entire Tenant consume?” Its
platform-owned `spec.hard` contains only requests CPU/memory, limits CPU/memory,
and pods. LimitRange answers “what request and limit should a container receive
when it omits them?” It contains one `Container` item with `defaultRequest` and
`default`. Namespace-wide aggregate quota does not supply per-container
defaults, so both objects have distinct purposes.

The same manager, Tenant-name, and Tenant-UID markers used for Namespace safety
identify ownership. Existing unmanaged objects or objects with another Tenant
UID are conflicts and are never adopted. For owned objects, the operator fully
reconciles the policy spec and descriptive team/environment labels while
preserving third-party labels and annotations. Converged objects receive no
patch. Explicit watches map changes and deletions back to the marked Tenant.

Changing a profile updates the same two objects. Upsizing and downsizing are
both desired-state changes. A lower ResourceQuota does not evict running Pods;
it prevents further consumption while usage exceeds the new quota. A changed
LimitRange does not rewrite existing Pods and affects future admission only.
The operator never mutates or deletes Pods.

## Lifecycle and validation limits

No owner references or deletion code exist yet. If a Tenant is removed, its
Namespace, ResourceQuota, and LimitRange remain until Stage 8 defines guarded
cleanup. ResourceQuota status and usage are owned by Kubernetes quota
controllers, not this operator. Envtest verifies desired objects but does not
prove full quota accounting or LimitRange admission behavior; those require
live-cluster acceptance later.
