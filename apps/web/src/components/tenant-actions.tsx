"use client";
import { useState } from "react";
import type { TenantDetail } from "@/domain/platform";
import { profileCatalog } from "@/domain/profiles";
import { platformClient } from "@/platform/platform-client";

export function TenantActions({
  tenant,
  canEdit,
  canDelete,
}: {
  tenant: TenantDetail;
  canEdit: boolean;
  canDelete: boolean;
}) {
  const [mode, setMode] = useState<"none" | "edit" | "delete">("none");
  return (
    <>
      <div style={{ display: "flex", gap: 8 }}>
        {canEdit && (
          <button className="button" onClick={() => setMode("edit")}>
            Change profiles
          </button>
        )}
        {canDelete && (
          <button className="button danger" onClick={() => setMode("delete")}>
            Retire Tenant
          </button>
        )}
      </div>
      {mode === "edit" && (
        <EditDialog tenant={tenant} close={() => setMode("none")} />
      )}
      {mode === "delete" && (
        <DeleteDialog tenant={tenant} close={() => setMode("none")} />
      )}
    </>
  );
}

function EditDialog({
  tenant,
  close,
}: {
  tenant: TenantDetail;
  close: () => void;
}) {
  const [resourceProfile, setResource] = useState(tenant.resourceProfile);
  const [networkProfile, setNetwork] = useState(tenant.networkProfile);
  const [accessProfile, setAccess] = useState(tenant.accessProfile);
  const [message, setMessage] = useState("");
  const reducing =
    (tenant.resourceProfile === "large" && resourceProfile !== "large") ||
    (tenant.networkProfile !== "restricted" &&
      networkProfile === "restricted") ||
    (tenant.accessProfile !== "read-only" && accessProfile === "read-only");
  const save = async () => {
    const response = await platformClient.updateTenant({
      tenantId: tenant.id,
      expectedGeneration: tenant.generation,
      changes: { resourceProfile, networkProfile, accessProfile },
    });
    setMessage(response.change.message);
  };
  return (
    <div className="dialog-backdrop">
      <section
        className="dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="edit-title"
      >
        <h2 id="edit-title">Change requested profiles</h2>
        <div className="stack">
          <label>
            Resource profile
            <select
              value={resourceProfile}
              onChange={(e) =>
                setResource(e.target.value as typeof resourceProfile)
              }
            >
              {profileCatalog.resource.map((p) => (
                <option value={p.id} key={p.id}>
                  {p.title}
                </option>
              ))}
            </select>
          </label>
          <label>
            Network profile
            <select
              value={networkProfile}
              onChange={(e) =>
                setNetwork(e.target.value as typeof networkProfile)
              }
            >
              {profileCatalog.network.map((p) => (
                <option value={p.id} key={p.id}>
                  {p.title}
                </option>
              ))}
            </select>
          </label>
          <label>
            Access profile
            <select
              value={accessProfile}
              onChange={(e) =>
                setAccess(e.target.value as typeof accessProfile)
              }
            >
              {profileCatalog.access.map((p) => (
                <option value={p.id} key={p.id}>
                  {p.title}
                </option>
              ))}
            </select>
          </label>
          {reducing && (
            <div className="notice warning">
              This change may reduce capacity, connectivity, or team
              permissions. Existing workloads may be affected; the current
              backend does not guarantee a preview.
            </div>
          )}
          {message && (
            <div className="notice success" role="status">
              {message}
            </div>
          )}
        </div>
        <div className="dialog-actions">
          <button className="button" onClick={close}>
            Close
          </button>
          <button className="button primary" onClick={save}>
            Submit change
          </button>
        </div>
      </section>
    </div>
  );
}

function DeleteDialog({
  tenant,
  close,
}: {
  tenant: TenantDetail;
  close: () => void;
}) {
  const [policy, setPolicy] = useState(tenant.deletionPolicy);
  const [confirmation, setConfirmation] = useState("");
  const [approved, setApproved] = useState(false);
  const [message, setMessage] = useState("");
  const destructive = policy === "delete";
  const submit = async () => {
    const result = await platformClient.deleteTenant({
      tenantId: tenant.id,
      expectedUid: tenant.uid,
      policy,
      exactInstanceApproval: destructive
        ? { tenantUid: tenant.uid, confirmation }
        : undefined,
    });
    setMessage(result.change.message);
  };
  return (
    <div className="dialog-backdrop">
      <section
        className="dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="delete-title"
      >
        <h2 id="delete-title">Safely retire {tenant.name}</h2>
        <p>This is a lifecycle decision, not a generic delete action.</p>
        <div className="choice-grid" style={{ gridTemplateColumns: "1fr 1fr" }}>
          <label className="choice">
            <span>
              <input
                type="radio"
                checked={!destructive}
                onChange={() => setPolicy("retain")}
              />
              Retain infrastructure
            </span>
            <p>
              The Tenant object is removed; the environment and managed
              resources remain.
            </p>
          </label>
          <label className="choice">
            <span>
              <input
                type="radio"
                checked={destructive}
                onChange={() => setPolicy("delete")}
              />
              Clean up infrastructure
            </span>
            <p>
              The platform deletes owned managed resources after exact-instance
              approval.
            </p>
          </label>
        </div>
        {destructive && (
          <div className="notice danger" style={{ marginTop: 14 }}>
            <strong>Destructive cleanup</strong>
            <p>
              Exact-instance approval prevents an approval for an older Tenant
              from authorizing deletion of a replacement with the same name.
            </p>
            <label>
              <span>
                <input
                  type="checkbox"
                  checked={approved}
                  onChange={(e) => setApproved(e.target.checked)}
                />{" "}
                I understand managed resources will be deleted.
              </span>
            </label>
            <label>
              Type <strong>{tenant.name}</strong> to approve this exact instance
              <input
                value={confirmation}
                onChange={(e) => setConfirmation(e.target.value)}
              />
            </label>
          </div>
        )}
        {message && (
          <div
            className="notice success"
            role="status"
            style={{ marginTop: 14 }}
          >
            {message}
          </div>
        )}
        <div className="dialog-actions">
          <button className="button" onClick={close}>
            Cancel
          </button>
          <button
            className={destructive ? "button danger" : "button primary"}
            disabled={
              destructive && (!approved || confirmation !== tenant.name)
            }
            onClick={submit}
          >
            {destructive
              ? "Approve destructive cleanup"
              : "Remove Tenant; retain resources"}
          </button>
        </div>
      </section>
    </div>
  );
}
