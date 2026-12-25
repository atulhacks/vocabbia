import { type ApiDescription, apiDescription, type Operation, type Schema } from "@/lib/server";
import { Block } from "@/ui/docs/code";

export const metadata = { title: "API reference" };

const ORDER = ["Speech", "Jobs", "Voices", "Sharing", "Pronunciation", "Transcription", "Account"];

export default async function Page() {
  const api = await apiDescription();
  const calls = Object.entries(api?.paths ?? {}).flatMap(([path, methods]) =>
    Object.entries(methods).map(([method, call]) => ({ path, method, call })),
  );
  const groups = [...new Set([...ORDER, ...calls.map((c) => c.call.tags?.[0] ?? "Other")])]
    .map((name) => ({
      name,
      calls: calls.filter((c) => (c.call.tags?.[0] ?? "Other") === name),
    }))
    .filter((g) => g.calls.length);
  return (
    <>
      <h1>API reference</h1>
      <p className="intro">Every address, and what it takes.</p>
      {api ? (
        <>
          <Block name="Base address">{api.servers?.[0]?.url ?? ""}</Block>
          <p>
            Send your key with every request, as <code>Authorization: Bearer YOUR_KEY</code>. For
            your own tools there is an{" "}
            <a href={`${api.servers?.[0]?.url ?? ""}/openapi.json`}>OpenAPI description</a>.
          </p>
          {groups.map((g) => (
            <section key={g.name} className="grid min-w-0 gap-4">
              <h2>{g.name}</h2>
              {g.calls.map((c) => (
                <Call key={c.call.operationId} api={api} {...c} />
              ))}
            </section>
          ))}
        </>
      ) : (
        <p className="note">
          The reference can’t be loaded right now. Please try again in a minute.
        </p>
      )}
    </>
  );
}

const open = (api: ApiDescription, schema?: Schema): Schema | undefined =>
  schema?.$ref ? api.components.schemas[schema.$ref.split("/").pop() ?? ""] : schema;

function Call({
  api,
  path,
  method,
  call,
}: {
  api: ApiDescription;
  path: string;
  method: string;
  call: Operation;
}) {
  const [kind, sent] = Object.entries(call.requestBody?.content ?? {})[0] ?? [];
  const takes = open(api, sent?.schema);
  const extras = call.parameters?.filter((p) => p.in !== "path") ?? []; // Those show in the path.
  const [status, answer] = Object.entries(call.responses).find(([s]) => s !== "default") ?? [];
  const [type, given] = Object.entries(answer?.content ?? {})[0] ?? [];
  const gives = type === "application/json" ? open(api, given?.schema) : undefined;
  return (
    <article className="call" id={call.operationId}>
      <h3>{call.summary}</h3>
      <p className="path">
        <b>{method.toUpperCase()}</b> {path}
      </p>
      {call.description && <p>{call.description}</p>}
      {!!extras.length && (
        <Fields
          title="You can add"
          api={api}
          of={extras.map((p) => ({
            name: p.name,
            where: p.in,
            needed: p.required,
            schema: { ...p.schema, description: p.description ?? p.schema.description },
          }))}
        />
      )}
      {takes?.properties && (
        <Fields
          title={kind === "multipart/form-data" ? "You send, as a form" : "You send, as JSON"}
          api={api}
          of={Object.entries(takes.properties).map(([name, schema]) => ({
            name,
            needed: takes.required?.includes(name),
            schema,
          }))}
        />
      )}
      {gives?.properties ? (
        <Fields
          title={`You get (${status})`}
          api={api}
          of={Object.entries(gives.properties).map(([name, schema]) => ({ name, schema }))}
        />
      ) : (
        <p>
          <b>You get ({status}):</b>{" "}
          {status === "204" ? "nothing, because it worked." : answer?.description}
        </p>
      )}
    </article>
  );
}

interface Field {
  name: string;
  where?: string;
  needed?: boolean;
  schema: Schema;
}

function Fields({ title, api, of }: { title: string; api: ApiDescription; of: Field[] }) {
  return (
    <details>
      <summary className="cursor-pointer font-semibold">
        {title}: {of.map((f) => f.name).join(", ")}
      </summary>
      <dl className="fields pt-3">
        {of.map((f) => (
          <div key={f.name}>
            <dt>
              {f.name}
              <small>
                {[type(api, f.schema), f.where === "header" && "header", f.needed && "required"]
                  .filter(Boolean)
                  .join(", ")}
              </small>
            </dt>
            <dd>
              {f.schema.description} {rules(f.schema)}
            </dd>
          </div>
        ))}
      </dl>
    </details>
  );
}

function type(api: ApiDescription, schema: Schema): string {
  const one = open(api, schema);
  const kind = [one?.type].flat().filter((t) => t && t !== "null")[0] ?? "";
  if (one?.format === "binary") return "file";
  if (kind === "array") {
    const item = open(api, one?.items);
    return item?.properties ? "list of objects" : `list of ${item?.type}s`;
  }
  return one?.format === "date-time" ? "date and time" : kind;
}

function rules(s: Schema) {
  const said: string[] = [];
  if (s.enum) said.push(`One of: ${s.enum.join(", ")}.`);
  if (s.minimum !== undefined && s.maximum !== undefined)
    said.push(`From ${s.minimum} to ${s.maximum}.`);
  else if (s.minimum !== undefined) said.push(`At least ${s.minimum}.`);
  if (s.maxLength !== undefined) said.push(`Up to ${s.maxLength} characters.`);
  if (s.default !== undefined) said.push(`Normally ${s.default}.`);
  return said.join(" ");
}
