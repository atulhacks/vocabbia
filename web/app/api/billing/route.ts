import { backend, fromUs, person, refuse } from "@/lib/server";

const DO: Record<string, string> = {
  checkout: "/checkout",
  refresh: "/billing/refresh",
  cancel: "/billing/cancel",
};

/** The signed-in person's plan and payments. It works without a plan, because this is how to get one. */
async function billing(request: Request) {
  const buying = request.method === "POST";
  const what = new URL(request.url).searchParams.get("do") ?? "";
  if (buying && (!fromUs(request) || !Object.hasOwn(DO, what))) return refuse();
  const who = await person();
  if (!who)
    return Response.json(
      { error: { code: "signed_out", message: "Please sign in again." } },
      { status: 401 },
    );
  let body: string | undefined;
  if (what === "checkout") {
    const { plan } = (await request.json()) as { plan?: unknown };
    body = JSON.stringify({ plan: String(plan ?? "").slice(0, 40) });
  }
  const path = `/internal/workspaces/${who.workspace_id}${buying ? DO[what] : "/billing"}`;
  const answer = await backend(path, { method: request.method, body });
  return new Response(answer.body, {
    status: answer.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

export { billing as GET, billing as POST };
