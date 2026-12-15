import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  poweredByHeader: false,
  // Self-contained server for the production container (docs/DEPLOY.md).
  output: "standalone",
};

export default nextConfig;
