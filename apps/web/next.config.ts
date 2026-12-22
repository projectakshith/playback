import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  devIndicators: false,
  experimental: {
    staleTimes: {
      dynamic: 30,
      static: 300,
    },
  },
  images: {
    qualities: [75],
    formats: ["image/webp"],
    minimumCacheTTL: 14400,
  },
};

export default nextConfig;
