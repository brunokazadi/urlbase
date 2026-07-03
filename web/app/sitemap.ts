import type { MetadataRoute } from "next";

// Marketing pages are indexable (FR-039); short-link and preview pages are
// excluded via redirectd's X-Robots-Tag and the rule below.
export default function sitemap(): MetadataRoute.Sitemap {
  const base = process.env.PUBLIC_BASE_URL ?? "https://urlbase.example";
  const lastModified = new Date();
  return [
    { url: `${base}/`, lastModified, changeFrequency: "weekly", priority: 1 },
    {
      url: `${base}/about`,
      lastModified,
      changeFrequency: "monthly",
      priority: 0.7,
    },
    {
      url: `${base}/privacy`,
      lastModified,
      changeFrequency: "monthly",
      priority: 0.7,
    },
  ];
}
