"use client";

import { useState, type FormEvent } from "react";

import { csrfHeader } from "../lib/csrf";

type LinkResult = {
  slug: string;
  short_url: string;
  destination: string;
  expires_at?: string;
  anonymous_expiry_notice?: string;
};

type ApiErrorBody = { error?: { code?: string; message?: string } };

// US1 landing: paste → submit → copy in three actions (FR-011), specific
// errors and honest retry-after messaging (FR-002/FR-010), expiry stated
// with the concrete date plus a sign-in invitation (FR-008).
export default function LandingPage() {
  const [destination, setDestination] = useState("");
  const [result, setResult] = useState<LinkResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    setResult(null);
    setCopied(false);
    try {
      const resp = await fetch("/api/links", {
        method: "POST",
        headers: { "Content-Type": "application/json", ...csrfHeader() },
        body: JSON.stringify({ destination }),
      });
      const body = (await resp.json()) as LinkResult & ApiErrorBody;
      if (!resp.ok) {
        setError(
          body.error?.message ?? "Something went wrong. Please try again.",
        );
        return;
      }
      setResult(body);
    } catch {
      setError(
        "We couldn't reach the server. Check your connection and try again.",
      );
    } finally {
      setBusy(false);
    }
  }

  async function copy() {
    if (!result) return;
    await navigator.clipboard.writeText(result.short_url);
    setCopied(true);
  }

  return (
    <main style={{ maxWidth: "40rem", margin: "10vh auto", padding: "0 1rem" }}>
      <h1>URLBase</h1>
      <p>
        Fast, safe, honest short links: they resolve instantly, anyone can
        inspect them by adding <code>+</code>, and clicks are counted without
        surveilling anybody.
      </p>

      <form onSubmit={submit}>
        <label
          htmlFor="destination"
          style={{ display: "block", marginBottom: "0.25rem" }}
        >
          Link to shorten
        </label>
        <div style={{ display: "flex", gap: "0.5rem" }}>
          <input
            id="destination"
            name="destination"
            type="url"
            required
            placeholder="https://example.com/a-very-long-address"
            value={destination}
            onChange={(e) => setDestination(e.target.value)}
            style={{
              flex: 1,
              padding: "0.6rem",
              border: "1px solid var(--border)",
              borderRadius: "6px",
              background: "var(--bg)",
              color: "var(--fg)",
            }}
          />
          <button
            type="submit"
            disabled={busy}
            style={{
              padding: "0.6rem 1.2rem",
              border: "none",
              borderRadius: "6px",
              background: "var(--accent)",
              color: "var(--accent-fg)",
              cursor: "pointer",
            }}
          >
            {busy ? "Shortening…" : "Shorten"}
          </button>
        </div>
      </form>

      {error !== null && (
        <p role="alert" style={{ color: "var(--danger)", marginTop: "1rem" }}>
          {error}
        </p>
      )}

      {result !== null && (
        <section
          aria-label="Your short link"
          style={{
            marginTop: "1.5rem",
            padding: "1rem",
            background: "var(--surface)",
            border: "1px solid var(--border)",
            borderRadius: "8px",
          }}
        >
          <p
            style={{
              display: "flex",
              gap: "0.5rem",
              alignItems: "center",
              margin: 0,
            }}
          >
            <output data-testid="short-url" style={{ fontWeight: 600 }}>
              {result.short_url}
            </output>
            <button
              type="button"
              onClick={copy}
              style={{
                padding: "0.35rem 0.9rem",
                border: "1px solid var(--border)",
                borderRadius: "6px",
                background: "var(--bg)",
                color: "var(--fg)",
                cursor: "pointer",
              }}
            >
              {copied ? "Copied!" : "Copy"}
            </button>
          </p>
          {result.anonymous_expiry_notice !== undefined && (
            <p
              data-testid="expiry-notice"
              style={{ color: "var(--muted)", marginBottom: 0 }}
            >
              {result.anonymous_expiry_notice}{" "}
              <a href="/dashboard">Sign in to keep links forever</a>
            </p>
          )}
        </section>
      )}

      <nav style={{ marginTop: "3rem", display: "flex", gap: "1.5rem" }}>
        <a href="/about">About</a>
        <a href="/privacy">Privacy</a>
        <a href="/dashboard">Sign in</a>
      </nav>
    </main>
  );
}
