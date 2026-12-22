import type { Metadata } from "next";
import type { CSSProperties } from "react";
import "@fontsource-variable/inter";
import "lenis/dist/lenis.css";
import { Header } from "@/components/layout/header";
import { SmoothScroll } from "@/components/motion/smooth-scroll";
import { RouteMotion } from "@/components/motion/route-motion";
import { motionCssEase } from "@/components/motion/tokens";
import "./globals.css";
import "@/components/motion/film-open.css";

export const metadata: Metadata = {
  title: "Playback",
  description: "Your movies and shows, all in one place.",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en" style={{ "--motion-ease": motionCssEase } as CSSProperties}>
      <body>
        <SmoothScroll />
        <Header />
        <RouteMotion>{children}</RouteMotion>
      </body>
    </html>
  );
}
