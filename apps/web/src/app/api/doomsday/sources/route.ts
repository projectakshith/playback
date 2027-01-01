import { fetchDoomsdaySources } from "@/features/doomsday/plan";

export const dynamic = "force-dynamic";

export async function GET() {
  try {
    const result = await fetchDoomsdaySources();
    const sources = result.sources
      .filter((source) => Boolean(source.url))
      .map((source, index) => ({
        id: source.id ?? `source-${index}`,
        name: source.name ?? `Source ${index + 1}`,
        type: source.type ?? "hls",
        quality: source.quality ?? "",
        is4K: Boolean(source.is4K),
        proxyUrl: `/api/doomsday/stream?u=${encodeURIComponent(source.url ?? "")}`,
      }));
    if (!result.success || sources.length === 0) {
      return Response.json({ error: "No playable sources returned for Avengers: Doomsday." }, { status: 502 });
    }
    return Response.json(
      { title: "Avengers: Doomsday", year: 2026, activeProvider: result.activeProvider, sources },
      { headers: { "Cache-Control": "no-store" } },
    );
  } catch (error) {
    return Response.json(
      { error: error instanceof Error ? error.message : "Failed to resolve sources." },
      { status: 502 },
    );
  }
}
