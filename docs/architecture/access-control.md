# Tenant access control

Stage 5 maps the immutable Tenant team to one Kubernetes Group identity:

```text
payments -> tenant-platform:team:payments
```

Each Tenant Namespace contains `Role/tenant-access` and
`RoleBinding/tenant-team-access`. The binding has one `Group` subject and a
stable reference to the Role. Access-profile changes update Role rules without
changing the effectively immutable RoleBinding role reference.

Groups scale better than individual users: hundreds of teams and Tenant
environments require roughly one Role and one binding per Tenant rather than
bindings multiplied by every engineer. No `User`, broad authenticated group,
or individual email is stored in the Tenant API.

The group string is a Kubernetes-side contract, not proof that a corporate IdP
currently emits it. Kubernetes trusts authenticated group claims. Future OIDC
integration must connect a trusted IdP and directory membership to these team
identities; a browser assertion such as “I belong to Payments” must never be
trusted directly. IdP replacement should not require Tenant CR changes.

## Access profiles

`read-only` can view common Pods, logs, Services, Endpoints, ConfigMaps, Events,
application controllers, Jobs/CronJobs, and Ingresses. `standard` manages common
application resources and may delete Pods, read logs, and create port-forward
requests. `elevated-operations` additionally permits exec and scale operations.

No profile grants Secrets access, wildcard resources or verbs, `bind`,
`escalate`, `impersonate`, Namespace/capacity/RBAC administration, or
NetworkPolicy management. Elevated operations is not namespace administrator.
Production environments commonly need stricter mutation approval; future
security-hardening and identity stages own those controls.

The platform owns Role rules and RoleBinding subjects. Drift is repaired and
privilege downsizing removes stale rights. Unmanaged objects and mismatched
Tenant UIDs are not adopted. An unexpected RoleBinding role reference is an
error because Kubernetes treats it as immutable; Stage 5 does not delete and
recreate bindings.

No owner references exist. Stage 8 retains RBAC by default and deletes it only
through UID-approved, ownership-preflighted finalization. Workload
ServiceAccounts are still deliberately absent: the
Tenant API does not yet identify an application, repository, service, or
workload that would consume one. Future workload binding should create process
identities intentionally; the default ServiceAccount is not a platform workload
identity.
