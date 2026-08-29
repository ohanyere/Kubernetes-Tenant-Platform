import type { ActivityRecord } from "@/domain/platform";
export function ActivityList({ items }: { items: ActivityRecord[] }) {
  if (!items.length) return <p className="muted">No recent activity.</p>;
  return (
    <div>
      {items.map((item) => (
        <article className="activity" key={item.id}>
          <div className="split">
            <strong>{item.summary}</strong>
            <time className="muted small" dateTime={item.occurredAt}>
              {new Date(item.occurredAt).toLocaleString("en", {
                dateStyle: "medium",
                timeStyle: "short",
              })}
            </time>
          </div>
          <p>{item.detail}</p>
          <span className="muted small">
            {item.tenantName} · {item.actor}
          </span>
          {item.actorId && (
            <details>
              <summary>Audit details</summary>
              <div className="muted small">
                Event {item.id} · {item.eventType}
                {item.requestId ? ` · Request ${item.requestId}` : ""}
                {item.operationId ? ` · Operation ${item.operationId}` : ""}
              </div>
            </details>
          )}
        </article>
      ))}
    </div>
  );
}
