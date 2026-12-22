import type { Metadata } from "next";
import type { CSSProperties } from "react";
import { Montserrat } from "next/font/google";
import "lenis/dist/lenis.css";
import { Header } from "@/components/layout/header";
import { AmbientSpotlight } from "@/components/motion/ambient-spotlight";
import { SmoothScroll } from "@/components/motion/smooth-scroll";
import { RouteMotion } from "@/components/motion/route-motion";
import { motionCssEase } from "@/components/motion/tokens";
import "./globals.css";
import "@/components/motion/film-open.css";

const montserrat = Montserrat({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700", "800"],
  variable: "--font-montserrat",
  display: "swap",
});

export const metadata: Metadata = {
  title: "Playback",
  description: "Your movies and shows, all in one place.",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en" className={montserrat.variable} style={{ "--motion-ease": motionCssEase } as CSSProperties}>
      <body>
        <AmbientSpotlight />
        <SmoothScroll />
        <Header />
        <RouteMotion>{children}</RouteMotion>
      </body>
    </html>
  );
}
