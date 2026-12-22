import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  devIndicators: false,
  images: {
    qualities: [75],
    formats: ["image/webp"],
    minimumCacheTTL: 14400,
  },
};

export default nextConfig;
