"use client";

import { gsap } from "gsap";
import { CustomEase } from "gsap/CustomEase";
import { ScrollTrigger } from "gsap/ScrollTrigger";
import { useGSAP } from "@gsap/react";
import { crossfadeCurve, crossfadeEase, filmOpenTransition, motionCurve, motionEase } from "./tokens";

gsap.registerPlugin(useGSAP);

if (typeof window !== "undefined") {
  gsap.registerPlugin(CustomEase, ScrollTrigger);
  CustomEase.create(motionEase, motionCurve);
  CustomEase.create(crossfadeEase, crossfadeCurve);
  gsap.defaults({ ease: motionEase, force3D: true });
}

export function prefersReducedMotion() {
  return typeof window !== "undefined" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

export function isOpeningFilm() {
  if (typeof document === "undefined") return false;
  const selector = `:active-view-transition-type(${filmOpenTransition})`;
  return CSS.supports(`selector(${selector})`) && document.documentElement.matches(selector);
}

export { gsap, ScrollTrigger, useGSAP, motionEase, crossfadeEase };
