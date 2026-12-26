# Vocabbia

A paid voice studio: clone a voice, type words, hear them spoken. On the web, in Telegram, or through our API.

The backend is Go, in [backend](backend/). The website is TypeScript and Next.js, in [web](web/). The plan is in [PLAN.md](PLAN.md), and the details are in [docs](docs/).

## Start

You need Go 1.27, Node 26 and pnpm (`npm install --global pnpm`). Postgres runs from inside the project.

```bash
make setup
```

```bash
make dev
```

| App | Address |
|---|---|
| Website | http://localhost:3000 |
| API | http://localhost:4000/readyz |
| Bot | http://localhost:4001/healthz |

On your own computer the website signs you in with any email address. It then asks for an access code, which this makes:

```bash
curl -XPOST localhost:4000/admin/access-codes -H 'Authorization: Bearer dev-admin' -H 'Content-Type: application/json' -d '{"plan":"creator","days":30}'
```

To open the admin panel at `/admin`, sign in once and then make yourself an admin. Your workspace ID is in http://localhost:3000/api/v1/me:

```bash
curl -XPUT localhost:4000/admin/workspaces/WORKSPACE_ID/role -H 'Authorization: Bearer dev-admin' -H 'Content-Type: application/json' -d '{"role":"admin"}'
```

The worker runs too, but has no address. `/readyz` says whether it is alive. The backend restarts by itself when a Go or SQL file changes. Local data lives in `.data`; delete that folder to start fresh. Private settings, such as a bot token, go in a `.env` file, which git ignores.

## Hear it speak

Put your Cartesia key in a file called `.env` in this folder, as `CARTESIA_API_KEY=...`, and restart `make dev`. Then, in a second terminal:

```bash
make try TEXT="Namaste! Vocabbia bol raha hai." LANGUAGE=hi
```

It makes an access code, unlocks a workspace, creates an API key and saves `vocabbia.mp3`, the same path a customer takes.

## Everyday commands

| Command | Does |
|---|---|
| `make check` | Everything GitHub checks except the Docker images |
| `make test` | Backend tests, against a real throwaway Postgres |
| `make format` | Tidies the code |
| `make generate` | Rebuilds Go code after a change in `backend/internal/db/queries` |

To change the database, add a new numbered file in `backend/internal/db/migrations`. Never edit one that has been deployed.

## Deploy

`render.yaml` describes every service. Values marked `sync: false` are typed into Render's dashboard by hand. On Render, choose **New → Blueprint** and pick this repository. New commits deploy only after GitHub's checks pass, and only the folder the newest commit changed. So push backend and website commits one at a time, or deploy the other service by hand. `compose.yaml` runs the same images on any server with Docker.
