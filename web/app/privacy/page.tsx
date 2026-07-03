import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Privacy — URLBase",
  description: "Exactly what URLBase does and does not collect.",
};

// The privacy page states exactly what is and is not collected (FR-040,
// SC-008). The three mandated disclosures — transient rate-limit network
// addresses, indefinite non-personal click aggregates, and ban-enforcement
// account records — are asserted by web/e2e/privacy.spec.ts.
export default function PrivacyPage() {
  return (
    <main style={{ maxWidth: "40rem", margin: "8vh auto", padding: "0 1rem" }}>
      <h1>Privacy</h1>
      <p>
        URLBase counts clicks without surveilling the people who click. Here is
        exactly what we collect and what we don&apos;t.
      </p>

      <h2>What we do not collect</h2>
      <ul>
        <li>
          No cookies on the redirect path. Clicking a short link sets nothing on
          your browser.
        </li>
        <li>
          No fingerprinting. We don&apos;t combine headers, fonts, or screen
          size to identify you.
        </li>
        <li>
          No per-visitor identifier of any kind in our click analytics. There is
          no ID, session, or device token in any click record.
        </li>
        <li>
          Your network address is never stored. It is used only during the
          handling of a single click&apos;s request to derive a country, and
          then discarded.
        </li>
      </ul>

      <h2>What we do collect</h2>
      <ul>
        <li>
          <strong>Transient network addresses for rate limiting.</strong> When
          you create a link anonymously or report a link without an account, we
          hold your network address briefly in a rate-limit counter that ages
          out within an hour. It is operational data, not analytics, and it is
          not retained beyond the limit window.
        </li>
        <li>
          <strong>Non-personal click aggregates, kept indefinitely.</strong>{" "}
          Each click records the link, the time, the referring website&apos;s
          domain, and the country — nothing else. These aggregates contain no
          personal data, so we keep them so link owners can see their traffic
          over time.
        </li>
        <li>
          <strong>Account records for creators who sign in.</strong> We store
          your verified email address and the OAuth provider you used (Google or
          GitHub), and, if you register a password, a salted, deliberately slow
          bcrypt hash of it — never the plain-text password, which is never
          persisted, logged, or sent back in any response. An account may carry
          a password alongside Google or GitHub, and you can sign in either way.
          If you delete your account, we erase your personal data; if an account
          is disabled by the operator for abuse, we retain the minimum record
          needed to enforce the ban.
        </li>
        <li>
          <strong>Link destinations and slugs.</strong> The long URL you shorten
          and the short slug we generate are stored to make the link work. If
          you delete a link, the destination is scrubbed; the slug is retired
          permanently and never reused.
        </li>
      </ul>

      <h2>Search engines</h2>
      <p>
        Our marketing pages (this one, About, and the landing page) are
        indexable. Short-link redirects and preview pages are excluded from
        indexing so they don&apos;t appear in search results.
      </p>

      <p>
        <a href="/">Shorten a link</a> · <a href="/about">About</a>
      </p>
    </main>
  );
}
