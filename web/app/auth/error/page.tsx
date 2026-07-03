// Failed or cancelled sign-ins land here with a specific reason; the page
// explains in plain language and offers retry, suggesting the alternative
// provider when this one misbehaved (FR-017/FR-018).

type Search = Promise<{ provider?: string; reason?: string }>;

const explanations: Record<string, string> = {
  cancelled:
    "You cancelled the sign-in before it finished. Nothing was created.",
  provider_error:
    "The sign-in provider didn't complete the hand-off. This is usually temporary on their side.",
  state_mismatch:
    "The sign-in attempt looked stale or didn't originate here, so we stopped it to be safe. This can happen if the page sat open for a while.",
  email_unverified:
    "Your email address isn't verified with that provider, and we only match accounts on verified emails. Verify it there, or use the other provider.",
  account_disabled:
    "This account has been disabled by the operator and can't sign in.",
  server_error:
    "Something went wrong on our side. Please try again in a moment.",
};

export default async function AuthErrorPage({
  searchParams,
}: {
  searchParams: Search;
}) {
  const params = await searchParams;
  const provider = params.provider === "github" ? "github" : "google";
  const other = provider === "google" ? "github" : "google";
  const otherLabel = other === "google" ? "Google" : "GitHub";
  const reason = params.reason ?? "server_error";
  const message = explanations[reason] ?? explanations["server_error"];
  const suggestAlternative =
    reason === "provider_error" || reason === "server_error";

  return (
    <main style={{ maxWidth: "32rem", margin: "15vh auto", padding: "0 1rem" }}>
      <h1>Sign-in didn&apos;t complete</h1>
      <p role="alert">{message}</p>
      <div
        style={{
          display: "flex",
          gap: "1rem",
          marginTop: "1.5rem",
          flexWrap: "wrap",
        }}
      >
        <a href={`/auth/${provider}/start`}>Try again</a>
        {suggestAlternative && (
          <a href={`/auth/${other}/start`}>
            Or continue with {otherLabel} instead
          </a>
        )}
        <a href="/">Back to shortening</a>
      </div>
    </main>
  );
}
