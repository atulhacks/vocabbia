import { backend, fromUs, refuse, sessionToken } from "@/lib/server";

/** The admin panel's way to the API, which decides who is on the team. */
async function pass(request: Request, { params }: RouteContext<"/api/admin/[...path]">) {
  const reading = request.method === "GET";
  if (!reading && !fromUs(request)) return refuse();
  const path = (await params).path.map(encodeURIComponent).join("/");
  const session = await sessionToken();
  if (path.includes("..")) return refuse();
  if (!session)
    return Response.json(
      { error: { code: "signed_out", message: "Please sign in again." } },
      { status: 401 },
    );
  const answer = await backend(`/internal/staff/${path}${new URL(request.url).search}`, {
    method: request.method,
    session,
    body: reading ? undefined : (await request.text()) || undefined,
  });
  return new Response(answer.body, {
    status: answer.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

export { pass as DELETE, pass as GET, pass as POST, pass as PUT };
