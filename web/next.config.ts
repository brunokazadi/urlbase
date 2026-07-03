import type { NextConfig } from "next";

const apidOrigin = process.env.APID_ORIGIN ?? "http://localhost:8081";

const nextConfig: NextConfig = {
  poweredByHeader: false,
  async rewrites() {
    // Dev-only proxy so the browser sees one origin; in production the
    // platform edge routes /api and /auth to apid (plan §Routing & edge).
    return [
      { source: "/api/:path*", destination: `${apidOrigin}/api/:path*` },
      // Only the OAuth flow endpoints proxy to apid; /auth/error is a web page.
      {
        source: "/auth/google/:path*",
        destination: `${apidOrigin}/auth/google/:path*`,
      },
      {
        source: "/auth/github/:path*",
        destination: `${apidOrigin}/auth/github/:path*`,
      },
      { source: "/auth/logout", destination: `${apidOrigin}/auth/logout` },
      // Email/password auth endpoints (002-user-auth).
      { source: "/auth/register", destination: `${apidOrigin}/auth/register` },
      { source: "/auth/login", destination: `${apidOrigin}/auth/login` },
    ];
  },
};

export default nextConfig;
