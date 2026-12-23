import type { Metadata } from "next";
import type { CSSProperties } from "react";
import { DM_Sans, Inter, Montserrat } from "next/font/google";
import "lenis/dist/lenis.css";
import { Header } from "@/components/layout/header";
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

const inter = Inter({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-inter",
  display: "swap",
});

const dmSans = DM_Sans({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-dm-sans",
  display: "swap",
});

export const metadata: Metadata = {
  title: "Playback",
  description: "Your movies and shows, all in one place.",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html
      lang="en"
      className={`${montserrat.variable} ${inter.variable} ${dmSans.variable}`}
      style={{ "--motion-ease": motionCssEase } as CSSProperties}
    >
      <body>
        <SmoothScroll />
        <Header />
        <RouteMotion>{children}</RouteMotion>
      </body>
    </html>
  );
}
