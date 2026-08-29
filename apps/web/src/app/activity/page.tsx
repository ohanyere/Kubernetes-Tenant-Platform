import { ActivityList } from "@/components/activity-list";
import { platformClient } from "@/platform/platform-client";
export default async function ActivityPage() {
  const activity = await platformClient.listActivity({ pageSize: 50 });
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Activity</h1>
          <p className="muted">
            Durable Tenant requests, GitOps changes, and lifecycle transitions.
          </p>
        </div>
      </div>
      <section className="card">
        {activity.items.length ? (
          <ActivityList items={activity.items} />
        ) : (
          <p className="muted">No durable activity matches this view.</p>
        )}
      </section>
    </>
  );
}
