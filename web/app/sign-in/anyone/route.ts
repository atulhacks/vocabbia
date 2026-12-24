import { backend, fromUs, go, keepSession, refuse } from "@/lib/server";

/** Only works while the API allows it, which is on a developer's computer. */
export async function POST(request: Request) {
  if (!fromUs(request)) return refuse();
  const email = String((await request.formData()).get("email") ?? "");
  const answer = await backend("/internal/sign-in/anyone", {
    method: "POST",
    body: JSON.stringify({ email }),
  });
  if (!answer.ok) return go("/sign-in?problem=again");
  await keepSession(answer);
  return go("/speak");
}
