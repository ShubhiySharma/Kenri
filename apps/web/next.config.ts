import type { NextConfig } from "next";
import path from "node:path";

const supabaseUrl = process.env.SUPABASE_URL?.replace(/\/$/, "");

const nextConfig: NextConfig = {
  // ADR-0001: static export only, zero server runtime.
  output: "export",
  // Allow imports from packages/ (the citizen vault uses packages/consent).
  turbopack: { root: path.join(__dirname, "../..") },
  trailingSlash: true,
  images: {
    unoptimized: true,
  },
  ...(process.env.NODE_ENV === "development" &&
  supabaseUrl &&
  /^https:\/\/[a-z0-9]{20}\.supabase\.co$/i.test(supabaseUrl)
    ? {
        async rewrites() {
          return [
            {
              source: "/workspace-api/:path*",
              destination: `${supabaseUrl}/:path*`,
            },
          ];
        },
      }
    : {}),
};

export default nextConfig;
