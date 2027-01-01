import { defineConfig, type Plugin } from "vite";
import vinext from "vinext";
import { cloudflare } from "@cloudflare/vite-plugin";
import { createHash } from "node:crypto";
import path from "node:path";

// GSAP and its plugins schedule timers at module scope, which Cloudflare
// Workers forbids during server rendering. Server environments only need
// no-op GSAP symbols; the browser bundle still loads the real library.
function gsapServerStub(): Plugin {
  const virtualId = "\0virtual:gsap-server-stub";
  return {
    name: "gsap-server-stub",
    enforce: "pre",
    resolveId(id) {
      if (this.environment?.name === "client") return null;
      if (id === "gsap" || id.startsWith("gsap/") || id === "@gsap/react") {
        return virtualId;
      }
      return null;
    },
    load(id) {
      if (id !== virtualId) return null;
      return `
const noop = () => {};
const chain = new Proxy(function () {}, {
  get(_target, prop) {
    if (prop === "then") return undefined;
    if (prop === "registerPlugin") return noop;
    if (prop === "ticker") return { add: noop, remove: noop, lagSmoothing: noop };
    return chain;
  },
  apply() { return chain; },
});
export const gsap = chain;
export const ScrollTrigger = { update: noop, refresh: noop, getAll: () => [] };
export const CustomEase = { create: noop };
export function useGSAP() { return { context: { revert: noop, add: noop }, revert: noop }; }
export default gsap;
`;
    },
  };
}

export default defineConfig({
  plugins: [
    gsapServerStub(),
    vinext(),
    cloudflare({
      viteEnvironment: {
        name: "rsc",
        childEnvironments: ["ssr"],
      },
    }),
  ],
  css: {
    modules: {
      generateScopedName(name: string, filename: string) {
        const relativePath = path.relative(import.meta.dirname, filename.replace(/\?.*$/, "")).replaceAll("\\", "/");
        return `_${name}_${createHash("sha256").update(relativePath).digest("hex").slice(0, 7)}`;
      },
    },
  },
});
