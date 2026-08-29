# Platform API

The Stage 12.6 Go service is the product boundary between the portal and the
cluster-scoped `Tenant` API. It exposes developer intent under `/api/v1`; it
does not expose raw Kubernetes objects or controller-owned child resources.

Run locally only with explicit credentials and development authentication:

```sh
PLATFORM_API_KUBECONFIG=/absolute/path/to/kubeconfig \
AUTH_MODE=development go run ./cmd/server
```

With no `AUTH_MODE`, API requests are denied. Production OIDC is intentionally
not implemented until Stage 21. Kubernetes deployments use in-cluster
ServiceAccount identity and never fall back to a local kubeconfig.

Run `make platform-api-check` from the repository root. The public contract is
`openapi/platform-api-v1.yaml`; the deployment is a Kustomize base in `config`.
