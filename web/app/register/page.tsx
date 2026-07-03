"use client";

import { useState } from "react";

type ErrorBody = { error?: { code?: string; message?: string } };

// Register (FR-001..004): email + password form with per-error rendering
// (bad_email_format, weak_password_*, email_taken). Success lands on
// /dashboard. The plain-text password is sent only over the POST body and
// never rendered back (FR-005, SC-004).
export default function RegisterPage() {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const resp = await fetch("/auth/register", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      });
      if (resp.status === 201) {
        window.location.href = "/dashboard";
        return;
      }
      const body = (await resp.json().catch(() => ({}))) as ErrorBody;
      setError(
        body.error?.message ?? "Registration didn't complete. Try again.",
      );
    } catch {
      setError("We couldn't reach the server. Check your connection.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main style={{ maxWidth: "26rem", margin: "12vh auto", padding: "0 1rem" }}>
      <h1>Create your URLBase account</h1>
      <p>
        Signed-in creators get permanent links, optional expiry dates, a
        dashboard, and private analytics.
      </p>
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
          autoComplete="new-password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          style={inputStyle}
          aria-describedby="password-hint"
        />
        <p
          id="password-hint"
          style={{ fontSize: "0.85rem", color: "var(--muted)" }}
        >
          At least 8 characters, using at least two of: lowercase, uppercase,
          digits, symbols.
        </p>
        {error !== null && (
          <p role="alert" style={{ color: "var(--danger)" }}>
            {error}
          </p>
        )}
        <button type="submit" disabled={busy} style={buttonStyle}>
          {busy ? "Creating…" : "Create account"}
        </button>
      </form>
      <p style={{ marginTop: "1.5rem" }}>
        Already have an account? <a href="/login">Sign in</a> ·{" "}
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
