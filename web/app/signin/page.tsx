// Sign-in offers exactly two providers — no passwords exist anywhere in the
// product (FR-015).
export default function SignInPage() {
  return (
    <main style={{ maxWidth: "26rem", margin: "15vh auto", padding: "0 1rem" }}>
      <h1>Sign in to URLBase</h1>
      <p>
        Signed-in creators get permanent links, optional expiry dates, a
        dashboard, and private analytics.
      </p>
      <div style={{ display: "grid", gap: "0.75rem", marginTop: "1.5rem" }}>
        <a
          href="/auth/google/start"
          style={{
            display: "block",
            textAlign: "center",
            padding: "0.7rem",
            border: "1px solid var(--border)",
            borderRadius: "8px",
            textDecoration: "none",
            color: "var(--fg)",
            background: "var(--surface)",
          }}
        >
          Continue with Google
        </a>
        <a
          href="/auth/github/start"
          style={{
            display: "block",
            textAlign: "center",
            padding: "0.7rem",
            border: "1px solid var(--border)",
            borderRadius: "8px",
            textDecoration: "none",
            color: "var(--fg)",
            background: "var(--surface)",
          }}
        >
          Continue with GitHub
        </a>
      </div>
      <p style={{ marginTop: "1.5rem" }}>
        <a href="/">Back to shortening</a>
      </p>
    </main>
  );
}
