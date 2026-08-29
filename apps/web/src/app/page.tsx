import Link from "next/link";
import { ActivityList } from "@/components/activity-list";
import { Status } from "@/components/status";
import { getOverview } from "@/platform/queries";
export default async function OverviewPage() {
  const { tenants, total, activity, health } = await getOverview();
  const count = (phase: string) =>
    tenants.filter((tenant) => tenant.phase === phase).length;
  const attention = tenants.filter((tenant) => tenant.attention);
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Overview</h1>
          <p className="muted">
            Your environments and the work that needs attention.
          </p>
        </div>
        <Link className="button primary" href="/tenants/new">
          Create Tenant
        </Link>
      </div>
      <section className="grid stats" aria-label="Tenant summary">
        <div className="card stat">
          <span className="value">{total}</span>
          <span className="label">Scoped Tenants</span>
        </div>
        {["Ready", "Provisioning", "Degraded", "Terminating"].map((phase) => (
          <div className="card stat" key={phase}>
            <span className="value">{count(phase)}</span>
            <span className="label">{phase}</span>
          </div>
        ))}
      </section>
      <div className="grid two" style={{ marginTop: 16 }}>
        <section className="card">
          <div className="split">
            <h2>Requires attention</h2>
            <Link className="table-link small" href="/tenants?phase=Degraded">
              View inventory
            </Link>
          </div>
          <div className="stack">
            {attention.length ? (
              attention.slice(0, 4).map((tenant) => (
                <div key={tenant.id}>
                  <div className="split">
                    <Link className="table-link" href={`/tenants/${tenant.id}`}>
                      {tenant.name}
                    </Link>
                    <Status value={tenant.phase} />
                  </div>
                  <p className="muted">{tenant.attention}</p>
                </div>
              ))
            ) : (
              <p className="muted">Nothing requires action.</p>
            )}
          </div>
        </section>
        <section className="card">
          <h2>Control plane</h2>
          <div className="split">
            <div>
              <Status value={health.status} />
              <p className="muted">
                Controller is{" "}
                {health.controllerAvailable ? "available" : "unavailable"}
              </p>
            </div>
            <Link className="button" href="/platform-health">
              View health
            </Link>
          </div>
          <div className="definition">
            <span>Reconciliation success</span>
            <strong>{health.reconciliationSuccessPercent}%</strong>
          </div>
          <div className="definition">
            <span>Queue pressure</span>
            <strong>{health.queueDepth} pending</strong>
          </div>
        </section>
      </div>
      <section className="card" style={{ marginTop: 16 }}>
        <div className="split">
          <h2>Recent Tenant activity</h2>
          <Link className="table-link small" href="/activity">
            View all
          </Link>
        </div>
        <ActivityList items={activity} />
      </section>
    </>
  );
}
