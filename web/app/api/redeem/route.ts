import { backend, fromUs, person, refuse } from "@/lib/server";

/** Unlocks the studio with an access code. */
export async function POST(request: Request) {
  if (!fromUs(request)) return refuse();
  const who = await person();
  if (!who) {
    return Response.json(
      { error: { code: "signed_out", message: "Please sign in again." } },
      { status: 401 },
    );
  }
  const { code } = (await request.json()) as { code?: unknown };
  const answer = await backend(`/internal/workspaces/${who.workspace_id}/redeem`, {
    method: "POST",
    body: JSON.stringify({ code: String(code ?? "").slice(0, 60) }),
  });
  return new Response(answer.body, {
    status: answer.status,
    headers: { "Content-Type": "application/json" },
  });
}
