import { platformClient } from "@/platform/platform-client";
import type { ProfileDefinition } from "@/domain/platform";
export default async function ProfilesPage() {
  const catalog = await platformClient.getProfiles();
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Profiles</h1>
          <p className="muted">
            Platform-supported choices explained in engineering language.
          </p>
        </div>
      </div>
      {Object.entries(catalog).map(([kind, profiles]) => (
        <section className="card" style={{ marginBottom: 16 }} key={kind}>
          <h2>{kind[0].toUpperCase() + kind.slice(1)} profiles</h2>
          <div className="grid three">
            {profiles.map((profile: ProfileDefinition) => (
              <article key={profile.id}>
                <span className="tag">{profile.id}</span>
                <h3 style={{ marginTop: 10 }}>{profile.title}</h3>
                <p>{profile.summary}</p>
                <p className="muted">{profile.detail}</p>
                <details>
                  <summary>Limitations and fit</summary>
                  <p>
                    <strong>Good for:</strong> {profile.recommendedFor}
                  </p>
                  <p>
                    <strong>Limitations:</strong> {profile.limitations}
                  </p>
                </details>
              </article>
            ))}
          </div>
        </section>
      ))}
    </>
  );
}
