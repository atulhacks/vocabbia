import { backend, fromUs, refuse, sessionToken } from "@/lib/server";

const PASS_IN = ["content-type", "content-length", "range", "idempotency-key", "if-range"];
const PASS_OUT = [
  "content-type",
  "content-length",
  "content-range",
  "content-disposition",
  "accept-ranges",
  "last-modified",
  "cache-control",
  "retry-after",
  "idempotent-replayed",
  "x-job-id",
  "x-credits-used",
  "x-credits-remaining",
  "x-request-id",
];

/** The studio's way to the API: adds who is signed in, and streams both ways without storing. */
async function pass(request: Request, { params }: RouteContext<"/api/v1/[...path]">) {
  const reading = request.method === "GET" || request.method === "HEAD";
  if (!reading && !fromUs(request)) return refuse();
  const path = (await params).path.map(encodeURIComponent).join("/");
  if (path.includes("..")) return refuse();
  const sent = new Headers();
  for (const name of PASS_IN) {
    const value = request.headers.get(name);
    if (value) sent.set(name, value);
  }
  const init: RequestInit & { duplex?: "half" } = {
    method: request.method,
    headers: sent,
    signal: request.signal,
  };
  if (!reading && request.body) {
    init.body = request.body;
    init.duplex = "half";
  }
  const session = await sessionToken();
  if (!session) {
    return Response.json(
      { error: { code: "signed_out", message: "Please sign in again." } },
      { status: 401 },
    );
  }
  const answer = await backend(`/v1/${path}${new URL(request.url).search}`, { ...init, session });
  const back = new Headers({ "X-Accel-Buffering": "no" });
  for (const name of PASS_OUT) {
    const value = answer.headers.get(name);
    if (value) back.set(name, value);
  }
  return new Response(answer.body, { status: answer.status, headers: back });
}

export { pass as DELETE, pass as GET, pass as PATCH, pass as POST, pass as PUT };
