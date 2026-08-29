import { Status } from "@/components/status";
import { platformClient } from "@/platform/platform-client";

export default async function PlatformHealthPage() {
  const viewer = await platformClient.getViewer();
  if (!viewer.canViewPlatformHealth)
    return (
      <div className="notice warning">
        <h1>Platform health is not available for your role</h1>
        <p>
          Platform API authorization, not component visibility, controls this
          capability.
        </p>
      </div>
    );
  const health = await platformClient.getPlatformHealth();
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Platform health</h1>
          <p className="muted">
            Aggregate Tenant controller signals. No per-Tenant Prometheus
            dimensions.
          </p>
        </div>
        <Status value={health.status} />
      </div>
      <div className="notice" style={{ marginBottom: 16 }}>
        The Platform API health-provider boundary is active. Until a provider is
        configured, it truthfully reports impaired availability; the browser
        never queries Prometheus.
      </div>
      <section className="grid three">
        <HealthStat
          title="Reconciliation success"
          value={`${health.reconciliationSuccessPercent}%`}
          detail="Aggregate controller outcomes"
        />
        <HealthStat
          title="Failures · last hour"
          value={String(health.failuresLastHour)}
          detail="Bounded component/reason failures"
        />
        <HealthStat
          title="Ownership conflicts"
          value={String(health.ownershipConflicts)}
          detail="Protected resources left unchanged"
        />
        <HealthStat
          title="Successful mutations"
          value={String(health.mutationsLastHour)}
          detail="Writes confirmed by Kubernetes"
        />
        <HealthStat
          title="Queue pressure"
          value={String(health.queueDepth)}
          detail="Current aggregate pending work"
        />
        <HealthStat
          title="Controller"
          value={health.controllerAvailable ? "Available" : "Unavailable"}
          detail={`Updated ${new Date(health.updatedAt).toLocaleTimeString("en", { hour: "numeric", minute: "2-digit" })}`}
        />
      </section>
    </>
  );
}
function HealthStat({
  title,
  value,
  detail,
}: {
  title: string;
  value: string;
  detail: string;
}) {
  return (
    <article className="card">
      <div className="muted small">{title}</div>
      <div className="stat">{value}</div>
      <p>{detail}</p>
    </article>
  );
}
