import { DOOMSDAY_TITLE_ID, buildDoomsdayPlan } from "@/features/doomsday/plan";

export const dynamic = "force-dynamic";

interface Params {
  params: Promise<{ id: string }>;
}

export async function GET(request: Request, { params }: Params) {
  const { id } = await params;
  if (id !== DOOMSDAY_TITLE_ID) {
    return Response.json({ error: "Not found" }, { status: 404 });
  }
  const plan = await buildDoomsdayPlan(new URL(request.url).origin);
  const lines = [
    `${JSON.stringify({
      type: "provider",
      provider: "movenerds",
      status: plan.sources.length > 0 ? "ok" : "empty",
      sources: plan.sources.length,
      latencyMs: 0,
    })}\n`,
    `${JSON.stringify({ type: "done", plan })}\n`,
  ];
  return new Response(lines.join(""), {
    headers: {
      "Content-Type": "application/x-ndjson; charset=utf-8",
      "Cache-Control": "no-store",
    },
  });
}
