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
  return Response.json(plan, { headers: { "Cache-Control": "no-store" } });
}
