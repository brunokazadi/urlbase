"use client";

import { useState } from "react";

import { csrfHeader } from "../../lib/csrf";

// Account settings: the destructive, consequence-naming deletion confirmation
// (FR-020). The phrase must match the server's expectation exactly so the
// deletion is unambiguous and intentional.
const confirmPhrase = "delete my account and links";

export default function AccountPage() {
  const [typed, setTyped] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const ready = typed === confirmPhrase;

  async function destroy() {
    setBusy(true);
    setError(null);
    try {
      const resp = await fetch("/api/me", {
        method: "DELETE",
        headers: { "Content-Type": "application/json", ...csrfHeader() },
        body: JSON.stringify({ confirm: confirmPhrase }),
      });
      if (resp.status !== 204) {
        const err = (await resp.json().catch(() => ({}))) as {
          error?: { message?: string };
        };
        setError(
          err.error?.message ?? "Account deletion didn't complete. Try again.",
        );
        return;
      }
      window.location.href = "/";
    } catch {
      setError("We couldn't reach the server.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main style={{ maxWidth: "36rem", margin: "10vh auto", padding: "0 1rem" }}>
      <h1>Account</h1>
      <p>
        <a href="/dashboard">Back to your links</a>
      </p>

      <section
        style={{
          marginTop: "2rem",
          padding: "1.25rem",
          border: "1px solid var(--danger)",
          borderRadius: "8px",
          background: "var(--surface)",
        }}
      >
        <h2>Delete your account</h2>
        <p>
          This is permanent. <strong>All your links will stop resolving</strong>{" "}
          (they will show the deleted page), your personal data will be removed,
          and none of your slugs will ever be reused for anything else.
        </p>
        <p>
          To confirm, type <code>{confirmPhrase}</code> below.
        </p>
        <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
          <input
            type="text"
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            placeholder={confirmPhrase}
            style={{
              flex: 1,
              minWidth: "12rem",
              padding: "0.5rem",
              border: "1px solid var(--border)",
              borderRadius: "6px",
              background: "var(--bg)",
              color: "var(--fg)",
            }}
          />
          <button
            type="button"
            onClick={() => void destroy()}
            disabled={!ready || busy}
            style={{
              padding: "0.5rem 1rem",
              border: "none",
              borderRadius: "6px",
              background: ready ? "var(--danger)" : "var(--muted)",
              color: "var(--accent-fg)",
              cursor: ready ? "pointer" : "not-allowed",
            }}
          >
            {busy ? "Deleting…" : "Delete account"}
          </button>
        </div>
        {error !== null && (
          <p
            role="alert"
            style={{ color: "var(--danger)", marginTop: "0.5rem" }}
          >
            {error}
          </p>
        )}
      </section>
    </main>
  );
}
