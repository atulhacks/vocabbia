import type { NextConfig } from "next";

export default {
  output: "standalone",
  agentRules: false,
  experimental: { agentUpgrade: false }, // Or `next dev` writes files into the project.
  outputFileTracingRoot: import.meta.dirname,
  poweredByHeader: false,
  headers: async () => [
    {
      source: "/:path*",
      headers: [
        { key: "X-Content-Type-Options", value: "nosniff" },
        { key: "X-Frame-Options", value: "DENY" },
        {
          key: "Content-Security-Policy",
          value: "frame-ancestors 'none'; base-uri 'none'; object-src 'none'",
        },
        { key: "Permissions-Policy", value: "microphone=(self), camera=(), geolocation=()" },
        { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
      ],
    },
  ],
} satisfies NextConfig;
