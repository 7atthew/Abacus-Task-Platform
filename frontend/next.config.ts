import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Builds plain files into out/, which the Go server serves in production.
  output: "export",
};

export default nextConfig;
