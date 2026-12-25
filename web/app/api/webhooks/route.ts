import { backend, fromUs, person, refuse } from "@/lib/server";

const DO = ["test", "enable"];

/** The signed-in person's webhooks: list, create, delete, test, and what was sent. */
async function webhooks(request: Request) {
  if (request.method !== "GET" && !fromUs(request)) return refuse();
  const who = await person();
  if (!who)
    return Response.json(
      { error: { code: "signed_out", message: "Please sign in again." } },
      { status: 401 },
    );
  const { searchParams } = new URL(request.url);
  const id = searchParams.get("id");
  const what = searchParams.get("do") ?? "";
  let path = `/internal/workspaces/${who.workspace_id}/webhooks`;
  let body: string | undefined;
  if (id) path += `/${encodeURIComponent(id)}`;
  if (id && request.method === "GET") path += "/deliveries";
  if (request.method === "POST") {
    if (id && DO.includes(what)) path += `/${what}`;
    else {
      const { url } = (await request.json()) as { url?: unknown };
      body = JSON.stringify({ url: String(url ?? "").slice(0, 2000) });
    }
  }
  const answer = await backend(path, { method: request.method, body });
  if (answer.status === 204) return new Response(null, { status: 204 });
  return new Response(answer.body, {
    status: answer.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

export { webhooks as DELETE, webhooks as GET, webhooks as POST };
