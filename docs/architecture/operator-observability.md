# Operator observability architecture

Stage 12 separates three responsibilities. `Tenant.status` is the durable, per-Tenant statement of desired and observed state (`NamespaceReady`, `CapacityReady`, `AccessReady`, `NetworkReady`, and `Ready`). Structured logs carry diagnostic identity and context for one reconciliation. Prometheus metrics describe aggregate control-plane behavior; they neither replace status nor retain Tenant history.

The manager reuses controller-runtime v0.23.3 metrics for reconciliation totals, errors, panics, latency, active workers, and configured worker count. Registered client-go workqueue metrics provide queue pressure, while the standard Go and process collectors provide runtime signals. There is deliberately no duplicate reconciliation histogram and no custom Go/process metric.

Custom metrics are intentionally small:

- `tenant_platform_reconcile_failures_total{component,reason}` counts failed capability outcomes. Both dimensions are finite enums; raw error text is never a label.
- `tenant_platform_managed_resource_mutations_total{resource_kind,operation}` counts only successful Kubernetes create, patch/update, and delete calls made by the controller. An update is represented as `operation="patch"`; failed calls and converged reads do not increment it.
- `tenant_platform_admission_rejections_total{reason}` counts rejected DELETE admission decisions. It does not add API calls or change admission behavior.

Identity labels—including Tenant, team, namespace, UID, user, email, request ID, trace ID, and resource name—are forbidden. Tenant identity is permitted in structured logs, where failures include component/reason and, for ownership conflicts, resource kind and deterministic resource name. Routine reconciliation starts are verbosity 1 to avoid steady-state info noise.

The default manager keeps authenticated and authorized HTTPS metrics on port `https`/8443 through an internal ClusterIP Service. The optional `operator/config/observability` package provides one ServiceMonitor and one PrometheusRule. It expects Prometheus Operator CRDs, a bearer-token Secret authorized through the existing metrics-reader RBAC, and the cert-manager metrics CA Secret. It never uses `insecureSkipVerify`. The package is not referenced by the default kustomization, so the core operator has no Prometheus dependency.

The dashboard at `docs/observability/tenant-operator-dashboard.json` is an aggregate platform-operator view. Alert thresholds are provisional operational defaults, not SLOs; Stage 23 load testing must calibrate them. Metrics collection is in-process and does not affect readiness, health, or reconciliation success.

No live Prometheus/Grafana stack was available for Stage 12. Runtime scraping, alert evaluation, dashboard rendering, webhook TLS, and live CNI/PSA/RBAC behavior therefore remain production-environment acceptance work.

Stage 13 may expose metrics from all three manager replicas because the metrics
server does not require leadership. Existing counter expressions aggregate
replicas with `sum`, and latency aggregates buckets with `sum by (le)` before
`histogram_quantile`. No leader-specific custom metric or identity label is
added; the Lease and dependency-provided logs/events are the authoritative
election signals.
