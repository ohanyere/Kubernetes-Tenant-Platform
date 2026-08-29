# Tenant desired-state integration

Production Tenant intent lives in a separately configured Git repository. This
repository contains offline-tested Argo CD templates, governance examples, and
a representative desired-state tree; it is not assumed to be production.

The path is `tenants/environments/<environment>/<team>/<tenant-name>.yaml`.
Each file contains one cluster-scoped `Tenant` and only its name and spec.
Runtime metadata, status, credentials, and controller-generated resources are
forbidden.

The ApplicationSet creates exactly three bounded Applications, one per current
environment. Replace `REPLACE_WITH_GITOPS_REPOSITORY_URL` before installation.
The AppProject allows only `Tenant`. Argo installation RBAC should grant only
Tenant get/list/watch/create/update/patch/delete; it needs no child-resource
authority.

Automated prune drives approved removal through existing retain or exact-UID
cleanup semantics. Self-heal restores spec drift. Only status, finalizers, and
the ephemeral destructive-approval annotation are ignored. No global Tenant
health customization is installed; Kubernetes conditions remain runtime truth.

Protect the default branch, require CI and review, disable force pushes, and use
environment CODEOWNERS. The GitHub App needs metadata read, contents read/write,
and pull requests read/write—no administrative or secret permissions.
