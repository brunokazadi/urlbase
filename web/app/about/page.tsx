import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "About — URLBase",
  description: "What URLBase is and why it exists.",
};

// Marketing page (indexable, SC-005): states the product's promise plainly.
export default function AboutPage() {
  return (
    <main style={{ maxWidth: "40rem", margin: "8vh auto", padding: "0 1rem" }}>
      <h1>About URLBase</h1>
      <p>
        URLBase is a URL shortener built around one promise: every short link is{" "}
        <strong>fast, safe, and honest</strong>.
      </p>
      <ul>
        <li>
          <strong>Fast.</strong> Links resolve near-instantly, with no cookies
          set and no script required.
        </li>
        <li>
          <strong>Safe.</strong> Every destination is checked against a
          malicious-URL reputation source before it&apos;s accepted, and anyone
          can inspect a link by adding <code>+</code> before visiting.
        </li>
        <li>
          <strong>Honest.</strong> Clicks are counted without surveilling the
          people who click — no cookies, no fingerprinting, no per-visitor
          identifiers.
        </li>
      </ul>
      <p>
        <a href="/">Shorten a link</a> · <a href="/privacy">Privacy</a>
      </p>
    </main>
  );
}
