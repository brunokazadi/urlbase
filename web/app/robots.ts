import type { MetadataRoute } from "next";

// Allow marketing pages; short-link and preview paths are noindex via the
// X-Robots-Tag header redirectd sets on every response (SC-006).
export default function robots(): MetadataRoute.Robots {
  const base = process.env.PUBLIC_BASE_URL ?? "https://urlbase.example";
  return {
    rules: {
      userAgent: "*",
      allow: "/",
      disallow: ["/dashboard", "/account", "/api/", "/auth/"],
    },
    sitemap: `${base}/sitemap.xml`,
  };
}
