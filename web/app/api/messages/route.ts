import { backend, fromUs, refuse, sessionToken } from "@/lib/server";

/** Anyone may write to us, signed in or not. */
export async function POST(request: Request) {
  if (!fromUs(request)) return refuse();
  const { topic, name, email, details, link } = (await request.json()) as Record<string, unknown>;
  const text = (value: unknown, most: number) =>
    String(value ?? "")
      .trim()
      .slice(0, most);
  const answer = await backend("/internal/messages", {
    method: "POST",
    session: await sessionToken(),
    body: JSON.stringify({
      topic: text(topic, 20),
      name: text(name, 100),
      email: text(email, 200),
      details: text(details, 4000),
      link: text(link, 500),
    }),
  });
  return new Response(answer.body, {
    status: answer.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}
