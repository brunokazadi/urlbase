"use client";

import { use, useEffect, useState } from "react";

type Breakdown = { Key: string; Count: number };
type DayCount = { Day: string; Count: number };
type Stats = {
  window: string;
  total_clicks_lifetime: number;
  clicks_by_day: DayCount[];
  by_source: Breakdown[];
  by_country: Breakdown[];
};

// Owner-facing analytics (FR-033/034): 7/30-day click counts with source and
// country breakdowns. Fresh clicks appear within a minute (FR-037). A
// zero-click link shows zeroed windows, not an error (FR-033).
export default function AnalyticsPage({
  params,
}: {
  params: Promise<{ slug: string }>;
}) {
  const { slug } = use(params);
  const [range, setRange] = useState<"7d" | "30d">("7d");
  const [stats, setStats] = useState<Stats | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      setError(null);
      try {
        const resp = await fetch(
          `/api/links/${slug}/analytics?window=${range}`,
        );
        if (resp.status === 401) {
          window.location.href = "/signin";
          return;
        }
        const body = (await resp.json()) as Stats & {
          error?: { message?: string };
        };
        if (!resp.ok) {
          setError(body.error?.message ?? "Couldn't load analytics.");
          return;
        }
        if (!cancelled) {
          setStats({
            ...body,
            clicks_by_day: body.clicks_by_day ?? [],
            by_source: body.by_source ?? [],
            by_country: body.by_country ?? [],
          });
        }
      } catch {
        if (!cancelled) setError("We couldn't reach the server.");
      }
    }
    void load();
    return () => {
      cancelled = true;
    };
  }, [slug, range]);

  return (
    <main style={{ maxWidth: "48rem", margin: "4vh auto", padding: "0 1rem" }}>
      <p>
        <a href="/dashboard">← Back to your links</a>
      </p>
      <h1>Analytics for {slug}</h1>
      <div style={{ display: "flex", gap: "0.5rem", marginBottom: "1.5rem" }}>
        {(["7d", "30d"] as const).map((w) => (
          <button
            key={w}
            type="button"
            onClick={() => setRange(w)}
            style={{
              padding: "0.4rem 0.9rem",
              border: "1px solid var(--border)",
              borderRadius: "6px",
              background: range === w ? "var(--accent)" : "var(--surface)",
              color: range === w ? "var(--accent-fg)" : "var(--fg)",
              cursor: "pointer",
            }}
          >
            {w === "7d" ? "7 days" : "30 days"}
          </button>
        ))}
      </div>

      {error !== null && (
        <p role="alert" style={{ color: "var(--danger)" }}>
          {error}
        </p>
      )}

      {stats !== null && (
        <>
          <p style={{ fontSize: "1.1rem" }}>
            <strong>{stats.total_clicks_lifetime}</strong> lifetime clicks
          </p>

          <section>
            <h2>By day</h2>
            {stats.clicks_by_day.length === 0 ? (
              <p>No clicks in this window yet.</p>
            ) : (
              <ul style={{ listStyle: "none", padding: 0 }}>
                {stats.clicks_by_day.map((d) => (
                  <li key={d.Day}>
                    {d.Day}: {d.Count}
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section>
            <h2>By traffic source</h2>
            {stats.by_source.length === 0 ? (
              <p>No source data yet.</p>
            ) : (
              <ul style={{ listStyle: "none", padding: 0 }}>
                {stats.by_source.map((b) => (
                  <li key={b.Key}>
                    {b.Key}: {b.Count}
                  </li>
                ))}
              </ul>
            )}
            <p style={{ color: "var(--muted)", fontSize: "0.85rem" }}>
              Unknown referrers are grouped as &quot;direct&quot;.
            </p>
          </section>

          <section>
            <h2>By country</h2>
            {stats.by_country.length === 0 ? (
              <p>No country data yet.</p>
            ) : (
              <ul style={{ listStyle: "none", padding: 0 }}>
                {stats.by_country.map((b) => (
                  <li key={b.Key}>
                    {b.Key}: {b.Count}
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </main>
  );
}
