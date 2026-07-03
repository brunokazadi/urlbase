import type { NextConfig } from "next";

const apidOrigin = process.env.APID_ORIGIN ?? "http://localhost:8081";

const nextConfig: NextConfig = {
  poweredByHeader: false,
  async rewrites() {
    // Dev-only proxy so the browser sees one origin; in production the
    // platform edge routes /api and /auth to apid (plan §Routing & edge).
    return [
      { source: "/api/:path*", destination: `${apidOrigin}/api/:path*` },
      { source: "/auth/:path*", destination: `${apidOrigin}/auth/:path*` },
    ];
  },
};

export default nextConfig;
