"use client";

import { useCallback, useEffect, useState } from "react";

type LinkItem = {
  slug: string;
  short_url: string;
  destination: string;
  status: string;
  effective_status: string;
  created_at: string;
  expires_at?: string;
  total_clicks: number;
};

type ListResponse = { items: LinkItem[]; next_cursor?: string };

const statusLabel: Record<string, string> = {
  active: "Active",
  deactivated: "Deactivated",
  expired: "Expired",
  deleted: "Deleted",
  unavailable: "Unavailable",
};

// Dashboard (FR-021/022): list newest first with all columns, search,
// one-click copy, deactivate/reactivate, delete (confirmed), and expiry edit
// on not-yet-expired links. Suspended/disabled links show their status with a
// contact path and no review detail (FR-021). Empty state points at creation.
export default function DashboardPage() {
  const [items, setItems] = useState<LinkItem[]>([]);
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busySlug, setBusySlug] = useState<string | null>(null);
  const [confirmingDelete, setConfirmingDelete] = useState<string | null>(null);
  const [editingExpiry, setEditingExpiry] = useState<string | null>(null);
  const [expiryValue, setExpiryValue] = useState("");

  const fetchLinks = useCallback(async (q: string) => {
    setLoading(true);
    setError(null);
    try {
      const resp = await fetch(`/api/links?q=${encodeURIComponent(q)}`);
      if (resp.status === 401) {
        window.location.href = "/signin";
        return;
      }
      const body = (await resp.json()) as ListResponse & {
        error?: { message?: string };
      };
      if (!resp.ok) {
        setError(body.error?.message ?? "Couldn't load your links.");
        return;
      }
      setItems(body.items ?? []);
    } catch {
      setError("We couldn't reach the server. Check your connection.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void fetchLinks("");
  }, [fetchLinks]);

  function search(q: string) {
    setQuery(q);
    void fetchLinks(q);
  }

  async function copy(url: string) {
    await navigator.clipboard.writeText(url);
  }

  async function call(slug: string, method: string, body?: unknown) {
    setBusySlug(slug);
    try {
      const resp = await fetch(`/api/links/${slug}`, {
        method,
        headers: { "Content-Type": "application/json" },
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      if (!resp.ok && resp.status !== 204) {
        const err = (await resp.json().catch(() => ({}))) as {
          error?: { message?: string };
        };
        setError(err.error?.message ?? "That action didn't complete.");
        return false;
      }
      setError(null);
      await fetchLinks(query);
      return true;
    } catch {
      setError("We couldn't reach the server.");
      return false;
    } finally {
      setBusySlug(null);
    }
  }

  async function toggle(link: LinkItem) {
    const action = link.status === "deactivated" ? "reactivate" : "deactivate";
    await call(link.slug, "PATCH", { action });
  }

  async function remove(slug: string) {
    const ok = await call(slug, "DELETE");
    if (ok) setConfirmingDelete(null);
  }

  function startEditExpiry(link: LinkItem) {
    setEditingExpiry(link.slug);
    setExpiryValue(link.expires_at ? link.expires_at.slice(0, 10) : "");
  }

  async function saveExpiry(slug: string) {
    const trimmed = expiryValue.trim();
    await call(slug, "PATCH", { expires_on: trimmed === "" ? null : trimmed });
    setEditingExpiry(null);
  }

  async function clearExpiry(slug: string) {
    await call(slug, "PATCH", { expires_on: null });
    setEditingExpiry(null);
  }

  async function signOut() {
    setBusySlug("__signout");
    // CSRF double-submit: read the token cookie and mirror it into the header.
    const csrf = document.cookie.match(/urlbase_csrf=([^;]+)/)?.[1] ?? "";
    try {
      const resp = await fetch("/auth/logout", {
        method: "POST",
        headers: { "X-CSRF-Token": csrf },
      });
      if (resp.status !== 204) {
        setError("Sign-out didn't complete. Try again.");
        return;
      }
      window.location.href = "/";
    } catch {
      setError("We couldn't reach the server.");
    } finally {
      setBusySlug(null);
    }
  }

  return (
    <main style={{ maxWidth: "56rem", margin: "4vh auto", padding: "0 1rem" }}>
      <header
        style={{
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
          gap: "1rem",
          flexWrap: "wrap",
        }}
      >
        <h1>Your links</h1>
        <nav style={{ display: "flex", gap: "1rem" }}>
          <a href="/account">Account</a>
          <button
            type="button"
            onClick={() => void signOut()}
            disabled={busySlug === "__signout"}
          >
            Sign out
          </button>
        </nav>
      </header>

      <div style={{ margin: "1rem 0" }}>
        <label
          htmlFor="search"
          style={{ display: "block", marginBottom: "0.25rem" }}
        >
          Search links
        </label>
        <input
          id="search"
          type="search"
          placeholder="destination or slug"
          value={query}
          onChange={(e) => search(e.target.value)}
          style={{
            width: "100%",
            padding: "0.5rem",
            border: "1px solid var(--border)",
            borderRadius: "6px",
            background: "var(--bg)",
            color: "var(--fg)",
          }}
        />
      </div>

      {error !== null && (
        <p role="alert" style={{ color: "var(--danger)" }}>
          {error}
        </p>
      )}

      {loading ? (
        <p>Loading…</p>
      ) : items.length === 0 ? (
        <section
          style={{
            padding: "3rem 1rem",
            textAlign: "center",
            background: "var(--surface)",
            border: "1px solid var(--border)",
            borderRadius: "8px",
          }}
        >
          <h2>No links yet</h2>
          <p>Create your first link to see it here.</p>
          <p>
            <a
              href="/"
              style={{
                display: "inline-block",
                padding: "0.6rem 1.2rem",
                background: "var(--accent)",
                color: "var(--accent-fg)",
                borderRadius: "6px",
                textDecoration: "none",
              }}
            >
              Create a link
            </a>
          </p>
        </section>
      ) : (
        <ul
          style={{
            listStyle: "none",
            padding: 0,
            display: "grid",
            gap: "0.75rem",
          }}
        >
          {items.map((link) => {
            const inactive =
              link.effective_status !== "active" &&
              link.effective_status !== "deactivated";
            return (
              <li
                key={link.slug}
                style={{
                  padding: "0.75rem 1rem",
                  border: "1px solid var(--border)",
                  borderRadius: "8px",
                  background: "var(--surface)",
                }}
              >
                <div
                  style={{
                    display: "flex",
                    justifyContent: "space-between",
                    gap: "0.75rem",
                    flexWrap: "wrap",
                  }}
                >
                  <div style={{ minWidth: 0, flex: 1 }}>
                    <div
                      style={{
                        display: "flex",
                        gap: "0.5rem",
                        alignItems: "baseline",
                        flexWrap: "wrap",
                      }}
                    >
                      <strong>{link.short_url}</strong>
                      <span
                        style={{
                          fontSize: "0.8rem",
                          padding: "0.1rem 0.5rem",
                          borderRadius: "999px",
                          background:
                            link.effective_status === "active"
                              ? "var(--ok)"
                              : "var(--muted)",
                          color: "var(--accent-fg)",
                        }}
                      >
                        {statusLabel[link.effective_status] ??
                          link.effective_status}
                      </span>
                    </div>
                    <div
                      style={{ wordBreak: "break-all", color: "var(--muted)" }}
                    >
                      {link.destination || "(destination removed)"}
                    </div>
                    <div style={{ fontSize: "0.85rem", color: "var(--muted)" }}>
                      Created {new Date(link.created_at).toLocaleDateString()} ·{" "}
                      {link.expires_at
                        ? `Expires ${new Date(link.expires_at).toLocaleDateString()}`
                        : "Permanent"}{" "}
                      · {link.total_clicks} clicks ·{" "}
                      <a href={`/dashboard/${link.slug}/analytics`}>
                        Analytics
                      </a>
                    </div>
                    {inactive && (
                      <div
                        style={{ fontSize: "0.85rem", marginTop: "0.25rem" }}
                      >
                        This link is unavailable.{" "}
                        <a href="mailto:operator@urlbase.example">
                          Contact the operator
                        </a>{" "}
                        if you believe this is a mistake.
                      </div>
                    )}
                  </div>
                  <div
                    style={{
                      display: "flex",
                      flexDirection: "column",
                      gap: "0.4rem",
                      alignItems: "stretch",
                    }}
                  >
                    <button
                      type="button"
                      onClick={() => void copy(link.short_url)}
                      disabled={busySlug === link.slug}
                    >
                      Copy
                    </button>
                    {!inactive && (
                      <>
                        <button
                          type="button"
                          onClick={() => void toggle(link)}
                          disabled={busySlug === link.slug}
                        >
                          {link.status === "deactivated"
                            ? "Reactivate"
                            : "Deactivate"}
                        </button>
                        {editingExpiry === link.slug ? (
                          <div
                            style={{
                              display: "flex",
                              gap: "0.25rem",
                              flexWrap: "wrap",
                            }}
                          >
                            <input
                              type="date"
                              value={expiryValue}
                              onChange={(e) => setExpiryValue(e.target.value)}
                              style={{
                                padding: "0.3rem",
                                border: "1px solid var(--border)",
                                borderRadius: "4px",
                                background: "var(--bg)",
                                color: "var(--fg)",
                              }}
                            />
                            <button
                              type="button"
                              onClick={() => void saveExpiry(link.slug)}
                              disabled={busySlug === link.slug}
                            >
                              Save
                            </button>
                            {link.expires_at && (
                              <button
                                type="button"
                                onClick={() => void clearExpiry(link.slug)}
                                disabled={busySlug === link.slug}
                              >
                                Remove
                              </button>
                            )}
                            <button
                              type="button"
                              onClick={() => setEditingExpiry(null)}
                            >
                              Cancel
                            </button>
                          </div>
                        ) : (
                          <button
                            type="button"
                            onClick={() => startEditExpiry(link)}
                            disabled={busySlug === link.slug}
                          >
                            {link.expires_at ? "Edit expiry" : "Add expiry"}
                          </button>
                        )}
                      </>
                    )}
                    {!inactive &&
                      (confirmingDelete === link.slug ? (
                        <div
                          style={{
                            display: "flex",
                            gap: "0.25rem",
                            flexWrap: "wrap",
                          }}
                        >
                          <span
                            style={{ width: "100%", color: "var(--danger)" }}
                          >
                            Delete permanently?
                          </span>
                          <button
                            type="button"
                            onClick={() => void remove(link.slug)}
                            disabled={busySlug === link.slug}
                          >
                            Yes, delete
                          </button>
                          <button
                            type="button"
                            onClick={() => setConfirmingDelete(null)}
                          >
                            Keep
                          </button>
                        </div>
                      ) : (
                        <button
                          type="button"
                          onClick={() => setConfirmingDelete(link.slug)}
                          disabled={busySlug === link.slug}
                        >
                          Delete
                        </button>
                      ))}
                  </div>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </main>
  );
}
