#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'operator observability validation error: %s\n' "$*" >&2; exit 1; }

metrics=operator/internal/metrics/metrics.go
controller=operator/internal/controller/tenant_controller.go
webhook=operator/internal/webhook/v1alpha1/tenant_webhook.go
overlay=operator/config/observability
service=operator/config/default/metrics_service.yaml
rule="$overlay/prometheusrule.yaml"
monitor="$overlay/servicemonitor.yaml"
dashboard=docs/observability/tenant-operator-dashboard.json

for file in "$metrics" "$rule" "$monitor" "$dashboard" docs/observability/operator-sli.md docs/architecture/operator-observability.md docs/operations/operator-runbook.md; do
  [[ -f "$file" ]] || fail "$file is missing"
done

for metric in tenant_platform_reconcile_failures_total tenant_platform_managed_resource_mutations_total tenant_platform_admission_rejections_total; do
  grep -q "Name: \"$metric\"" "$metrics" || fail "$metric is missing"
done
if grep -Eq 'Name: "tenant_(reconcile_duration_seconds|ready|status)|controller_runtime_|workqueue_|process_|go_' "$metrics"; then
  fail 'custom package duplicates built-in or declares per-Tenant metrics'
fi
if grep -Eq '\[\]string\{[^}]*("tenant"|"tenant_name"|"namespace"|"team"|"uid"|"user"|"username"|"email"|"request_id"|"trace_id"|"resource_name")' "$metrics"; then
  fail 'custom metric has a prohibited identity label'
fi
grep -q '\[\]string{"component", "reason"}' "$metrics" || fail 'failure labels are not the bounded contract'
grep -q '\[\]string{"resource_kind", "operation"}' "$metrics" || fail 'mutation labels are not the bounded contract'
grep -q '\[\]string{"reason"}' "$metrics" || fail 'admission labels are not the bounded contract'
grep -q 'if err == nil' "$controller" || fail 'delete success instrumentation is missing'
grep -q 'createManaged' "$controller" || fail 'create mutation instrumentation is missing'
grep -q 'patchManaged' "$controller" || fail 'patch mutation instrumentation is missing'
grep -q 'ObserveAdmissionRejection' "$webhook" || fail 'DELETE rejection instrumentation is missing'

grep -q '^kind: ServiceMonitor$' "$monitor" || fail 'ServiceMonitor kind is missing'
grep -q 'interval: 30s' "$monitor" || fail 'ServiceMonitor interval is not 30s'
grep -q 'port: https' "$monitor" || fail 'ServiceMonitor does not use the named HTTPS port'
grep -q 'scheme: https' "$monitor" || fail 'ServiceMonitor is not HTTPS'
grep -q 'key: ca.crt' "$monitor" || fail 'ServiceMonitor does not verify the metrics CA'
if grep -q 'insecureSkipVerify: true' "$monitor"; then fail 'ServiceMonitor disables TLS verification'; fi
if grep -Eqi 'platform\.example\.io/(tenant|team)|tenant_name:|tenant:|team:|uid:' "$monitor"; then fail 'ServiceMonitor selects Tenant identity'; fi
grep -q '^kind: PrometheusRule$' "$rule" || fail 'PrometheusRule kind is missing'
for metric in controller_runtime_reconcile_total controller_runtime_reconcile_errors_total controller_runtime_reconcile_panics_total controller_runtime_reconcile_time_seconds tenant_platform_reconcile_failures_total; do
  grep -q "$metric" "$rule" || fail "PrometheusRule does not reference $metric"
done
if grep -Eq 'by \([^)]*(tenant|team|namespace|uid)|\{[^}]*(tenant|team|namespace|uid)=' "$rule" "$dashboard"; then
  fail 'PromQL contains a prohibited identity dimension'
fi

python3 -m json.tool "$dashboard" >/dev/null || fail 'dashboard JSON is invalid'
python3 - "$rule" "$monitor" <<'PY'
import sys
for path in sys.argv[1:]:
    text = open(path, encoding="utf-8").read()
    if "apiVersion: monitoring.coreos.com/v1" not in text:
        raise SystemExit(f"{path}: monitoring API missing")
PY

if command -v promtool >/dev/null 2>&1; then promtool check rules "$rule"; fi
if [[ -x operator/bin/kustomize ]]; then
  operator/bin/kustomize build "$overlay" >/dev/null
else
  grep -q -- '- servicemonitor.yaml' "$overlay/kustomization.yaml" || fail 'ServiceMonitor is absent from optional kustomization'
  grep -q -- '- prometheusrule.yaml' "$overlay/kustomization.yaml" || fail 'PrometheusRule is absent from optional kustomization'
fi

grep -q '^kind: Service$' "$service" || fail 'metrics Service is missing'
if grep -Eq 'type: (LoadBalancer|NodePort)|externalIPs:|loadBalancerIP:' "$service"; then fail 'metrics Service is public'; fi
if grep -R -Eq 'kind: (Prometheus|Grafana|Loki|Alertmanager)$|pagerduty|slack|receiver:' operator/config/observability; then fail 'observability overlay installs a stack or receiver'; fi
if grep -q 'config/observability' operator/config/default/kustomization.yaml; then fail 'observability overlay became a core dependency'; fi
if grep -Eq 'monitoring.coreos.com' operator/config/rbac/role.yaml; then fail 'manager received monitoring API RBAC'; fi

[[ "$(sha256sum operator/config/crd/bases/platform.example.io_tenants.yaml | cut -d' ' -f1)" == 013028eebb00d6e78f97a668216fafaf5677d1c312f13b4a71ddcd03ffff0b80 ]] || fail 'Tenant CRD changed'
[[ "$(sha256sum operator/config/rbac/role.yaml | cut -d' ' -f1)" == d985ed513ef77b08b486004331d43d6057b6defa090663caae8866e30573cf32 ]] || fail 'manager RBAC changed'
[[ "$(sha256sum operator/config/webhook/manifests.yaml | cut -d' ' -f1)" == fb234e54c6b7cc14f999df8fd4d5bda53a25d6ec26d3bd0965dca398f24552ab ]] || fail 'DELETE-only webhook manifest changed'
[[ "$(sha256sum operator/config/manager/manager.yaml | cut -d' ' -f1)" == 33b94dcae9430e249247a3aaf64bce409ae0caa1c584332115269d42259692fd ]] || fail 'Stage 13 manager HA/security manifest changed'
[[ "$(sha256sum operator/internal/security/pod_security.go | cut -d' ' -f1)" == f289e56e9c90a0af00975b5a2e462066899c38fc0aa41e5c75e1634dee15350f ]] || fail 'Stage 11 Pod security changed'
if grep -R -Eq 'MaxConcurrentReconciles|NewItemExponentialFailureRateLimiter|PodDisruptionBudget|topologySpreadConstraints|podAntiAffinity' operator/internal operator/config/observability; then fail 'Stage 13 concurrency or HA work was introduced'; fi

printf 'Bounded metrics, secure optional monitoring artifacts, PromQL, dashboard, and Stage 12 boundaries passed.\n'
