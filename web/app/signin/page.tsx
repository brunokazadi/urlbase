// Sign-in offers Google and GitHub OAuth, plus email/password as a second
// sign-in method (002-user-auth amends FR-015 to allow passwords alongside
// the providers).
export default function SignInPage() {
  return (
    <main style={{ maxWidth: "26rem", margin: "15vh auto", padding: "0 1rem" }}>
      <h1>Sign in to URLBase</h1>
      <p>
        Signed-in creators get permanent links, optional expiry dates, a
        dashboard, and private analytics.
      </p>
      <div style={{ display: "grid", gap: "0.75rem", marginTop: "1.5rem" }}>
        <a href="/auth/google/start" style={providerStyle}>
          Continue with Google
        </a>
        <a href="/auth/github/start" style={providerStyle}>
          Continue with GitHub
        </a>
      </div>
      <p style={{ marginTop: "1.5rem", textAlign: "center" }}>
        <a href="/register">or register with email</a>
      </p>
      <p style={{ marginTop: "1.5rem" }}>
        <a href="/">Back to shortening</a>
      </p>
    </main>
  );
}

const providerStyle: React.CSSProperties = {
  display: "block",
  textAlign: "center",
  padding: "0.7rem",
  border: "1px solid var(--border)",
  borderRadius: "8px",
  textDecoration: "none",
  color: "var(--fg)",
  background: "var(--surface)",
};
