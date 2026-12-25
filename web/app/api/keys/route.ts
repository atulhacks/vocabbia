import { backend, fromUs, person, refuse } from "@/lib/server";

/** The signed-in person's API keys: list, create and revoke. */
async function keys(request: Request) {
  if (request.method !== "GET" && !fromUs(request)) return refuse();
  const who = await person();
  if (!who)
    return Response.json(
      { error: { code: "signed_out", message: "Please sign in again." } },
      { status: 401 },
    );
  let path = `/internal/workspaces/${who.workspace_id}/keys`;
  let body: string | undefined;
  if (request.method === "DELETE")
    path += `/${encodeURIComponent(new URL(request.url).searchParams.get("id") ?? "")}`;
  if (request.method === "POST") {
    const { name, limit, voices } = (await request.json()) as {
      name?: unknown;
      limit?: unknown;
      voices?: unknown;
    };
    body = JSON.stringify({
      name: String(name ?? "").slice(0, 60),
      scopes: [
        "speech:write",
        "voices:read",
        "usage:read",
        ...(voices === true ? ["voices:write"] : []),
      ],
      ...(typeof limit === "number" && { credit_limit: limit }),
    });
  }
  const answer = await backend(path, { method: request.method, body });
  return new Response(answer.body, {
    status: answer.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

export { keys as DELETE, keys as GET, keys as POST };
