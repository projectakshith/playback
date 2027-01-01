import { bindings, defineConfig, defineWorker } from "cf/config";

export default defineConfig({
  worker: defineWorker({
    name: "playback",
    entrypoint: "vinext/server/fetch-handler",
    compatibilityDate: "2026-12-31",
    assets: {
      htmlHandling: "none",
      notFoundHandling: "none",
      runWorkerFirst: [
        "/*",
        "!/_next/static/*",
        "!/*/_next/static/*",
        "!/doomsday-media/*",
        "!/doomsday-en.vtt",
      ],
    },
    env: {
      ASSETS: bindings.assets(),
    },
  }),
});
