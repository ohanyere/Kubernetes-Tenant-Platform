"use client";
import { zodResolver } from "@hookform/resolvers/zod";
import Link from "next/link";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { profileCatalog, profileDefinition } from "@/domain/profiles";
import { tenantIntentSchema, type TenantIntent } from "@/domain/platform";
import { platformClient } from "@/platform/platform-client";

const defaults: TenantIntent = {
  team: "",
  environment: "development",
  resourceProfile: "small",
  networkProfile: "restricted",
  accessProfile: "standard",
  deletionPolicy: "retain",
};
export function CreateTenantForm() {
  const [reviewing, setReviewing] = useState(false);
  const [result, setResult] = useState<string>();
  const {
    register,
    handleSubmit,
    control,
    trigger,
    formState: { errors, isSubmitting },
  } = useForm<TenantIntent>({
    resolver: zodResolver(tenantIntentSchema),
    defaultValues: defaults,
  });
  const values = useWatch({ control });
  const review = async () => {
    if (await trigger()) setReviewing(true);
  };
  const submit = handleSubmit(async (intent) => {
    const response = await platformClient.createTenant({ intent });
    setResult(response.change.message);
  });
  if (result)
    return (
      <div className="notice success" role="status">
        <h2>Request accepted</h2>
        <p>{result}</p>
        <Link className="button" href="/tenants">
          Return to inventory
        </Link>
      </div>
    );
  if (reviewing)
    return (
      <form onSubmit={submit} className="stack">
        <section className="card">
          <h2>Review request</h2>
          <p>
            You are asking for{" "}
            <strong>
              a {values.networkProfile} {values.environment} environment with{" "}
              {values.resourceProfile} capacity and {values.accessProfile} team
              access
            </strong>
            .
          </p>
          {Object.entries(values).map(([key, value]) => (
            <div className="definition" key={key}>
              <span>{key.replace(/([A-Z])/g, " $1")}</span>
              <strong>{value}</strong>
            </div>
          ))}
        </section>
        <section className="card">
          <h2>The platform will manage</h2>
          <p>
            Environment isolation, capacity guardrails, team access, network
            policy, readiness reporting, and safe lifecycle handling. You do not
            need to configure Namespaces, quotas, roles, bindings, security
            labels, or NetworkPolicies.
          </p>
          <div className="notice">
            The Platform API proposes a reviewed desired-state change. After
            merge, Argo CD applies Tenant intent and the controller owns the
            underlying Kubernetes resources.
          </div>
        </section>
        <div className="form-actions">
          <button
            className="button"
            type="button"
            onClick={() => setReviewing(false)}
          >
            Back
          </button>
          <button
            className="button primary"
            disabled={isSubmitting}
            type="submit"
          >
            Submit request
          </button>
        </div>
      </form>
    );
  return (
    <form className="stack" onSubmit={(event) => event.preventDefault()}>
      <section className="card">
        <h2>Environment identity</h2>
        <div className="form-grid">
          <label>
            Team
            <input
              {...register("team")}
              aria-describedby={errors.team ? "team-error" : undefined}
              placeholder="checkout"
            />
            {errors.team && (
              <span id="team-error" className="error">
                {errors.team.message}
              </span>
            )}
            <span className="field-help">
              The engineering team that owns this environment.
            </span>
          </label>
          <label>
            Environment
            <input
              {...register("environment")}
              aria-describedby={
                errors.environment ? "environment-error" : undefined
              }
              placeholder="staging"
            />
            {errors.environment && (
              <span id="environment-error" className="error">
                {errors.environment.message}
              </span>
            )}
            <span className="field-help">
              A lifecycle scope such as dev, staging, or prod.
            </span>
          </label>
        </div>
      </section>
      <ProfileChoices
        title="Resource profile"
        name="resourceProfile"
        items={profileCatalog.resource}
        register={register}
      />
      <ProfileChoices
        title="Network profile"
        name="networkProfile"
        items={profileCatalog.network}
        register={register}
      />
      <ProfileChoices
        title="Access profile"
        name="accessProfile"
        items={profileCatalog.access}
        register={register}
      />
      <section className="card">
        <h2>Retirement behavior</h2>
        <div className="choice-grid">
          <label className="choice">
            <span>
              <input
                type="radio"
                value="retain"
                {...register("deletionPolicy")}
              />
              Retain (safe default)
            </span>
            <p>Removing the Tenant leaves managed infrastructure in place.</p>
          </label>
          <label className="choice">
            <span>
              <input
                type="radio"
                value="delete"
                {...register("deletionPolicy")}
              />
              Delete managed resources
            </span>
            <p>
              Destructive cleanup later requires approval tied to the exact
              Tenant instance.
            </p>
          </label>
        </div>
      </section>
      <div className="form-actions">
        <button className="button primary" type="button" onClick={review}>
          Review request
        </button>
      </div>
    </form>
  );
}
type Register = ReturnType<typeof useForm<TenantIntent>>["register"];
function ProfileChoices({
  title,
  name,
  items,
  register,
}: {
  title: string;
  name: "resourceProfile" | "networkProfile" | "accessProfile";
  items: typeof profileCatalog.resource;
  register: Register;
}) {
  return (
    <fieldset className="card" style={{ border: undefined }}>
      <legend>
        <h2>{title}</h2>
      </legend>
      <div className="choice-grid">
        {items.map((item) => (
          <label className="choice" key={item.id}>
            <span>
              <input type="radio" value={item.id} {...register(name)} />
              {item.title}
            </span>
            <p>{item.summary}</p>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
export { defaults as createTenantDefaults, profileDefinition };
