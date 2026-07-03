"use client";

import { useState } from "react";

type ErrorBody = { error?: { code?: string; message?: string } };

// Log in (FR-006..012): email + password form. The wrong-password and
// unregistered-email cases render the SAME generic message (FR-012) — the
// server returns invalid_credentials for both. bad_email_format and
// rate_limited remain specific because they help without enabling
// enumeration.
export default function LoginPage() {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const resp = await fetch("/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      });
      if (resp.status === 200) {
        window.location.href = "/dashboard";
        return;
      }
      const body = (await resp.json().catch(() => ({}))) as ErrorBody;
      // invalid_credentials (401) is the generic message for both
      // wrong-password and unregistered-email — render it verbatim.
      setError(body.error?.message ?? "Sign-in didn't complete. Try again.");
    } catch {
      setError("We couldn't reach the server. Check your connection.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main style={{ maxWidth: "26rem", margin: "12vh auto", padding: "0 1rem" }}>
      <h1>Sign in to URLBase</h1>
      <form
        onSubmit={submit}
        style={{ display: "grid", gap: "0.75rem", marginTop: "1.5rem" }}
      >
        <label
          htmlFor="email"
          style={{ display: "block", marginBottom: "0.25rem" }}
        >
          Email
        </label>
        <input
          id="email"
          type="email"
          autoComplete="email"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          style={inputStyle}
        />
        <label
          htmlFor="password"
          style={{ display: "block", marginBottom: "0.25rem" }}
        >
          Password
        </label>
        <input
          id="password"
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          style={inputStyle}
        />
        {error !== null && (
          <p role="alert" style={{ color: "var(--danger)" }}>
            {error}
          </p>
        )}
        <button type="submit" disabled={busy} style={buttonStyle}>
          {busy ? "Signing in…" : "Sign in"}
        </button>
      </form>
      <p style={{ marginTop: "1.5rem" }}>
        No account? <a href="/register">Create one</a> ·{" "}
        <a href="/signin">Continue with Google or GitHub</a>
      </p>
      <p style={{ marginTop: "0.5rem" }}>
        <a href="/">Back to shortening</a>
      </p>
    </main>
  );
}

const inputStyle: React.CSSProperties = {
  width: "100%",
  padding: "0.5rem",
  border: "1px solid var(--border)",
  borderRadius: "6px",
  background: "var(--bg)",
  color: "var(--fg)",
};

const buttonStyle: React.CSSProperties = {
  padding: "0.6rem 1rem",
  border: "1px solid var(--border)",
  borderRadius: "6px",
  background: "var(--accent)",
  color: "var(--accent-fg)",
  cursor: "pointer",
};
