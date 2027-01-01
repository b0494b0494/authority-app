# Authority App

File and directory permissions with [OpenFGA](https://openfga.dev/), plus an assistant that turns
plain-language requests into permission changes **that you approve before they apply**.

Built with Go (Gin, GORM, SQLite), Next.js (React, Material UI), OpenFGA and the Claude API.

## Features

- Registration and login with JWT
- Upload a zip to register its directory tree; nothing is extracted and file contents are not stored
- `reader` / `writer` / `owner` permissions, inherited from parent directories
- A permission assistant: ask in your own words, then approve or reject what it proposes

## How the assistant works

```mermaid
sequenceDiagram
    actor User
    participant App as Backend
    participant Claude
    participant FGA as OpenFGA
    User->>App: "Let bob read handbook/public"
    App->>Claude: request and tools
    Claude->>App: list_resources, propose_change
    App->>FGA: check what the user may see and manage
    App-->>User: pending proposal
    User->>App: Approve
    App->>FGA: check ownership again, write the grant
```

The model has no tool that changes permissions, and its tools act only as the signed-in user.
A request is limited to 2000 bytes, 8 model turns, 10 proposals and 2 minutes.

Your request and the names of resources you can read are sent to the Claude API, which is billed
to your API account.

## Quick start

You need Docker with Docker Compose.

```bash
cp .env.example .env
```

Set `JWT_SECRET` in `.env` (`openssl rand -base64 48`). To enable the assistant, also set
`ANTHROPIC_API_KEY`; without it everything else works.

```bash
docker compose up --build
```

Open <http://localhost:3000>. Register two users (say `alice` and `bob`), log in as `alice`,
upload a zip, then ask: "let bob read handbook/public" (use a folder from your zip).

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `JWT_SECRET` | required | Signs login tokens; at least 32 bytes |
| `ANTHROPIC_API_KEY` | none | Enables the assistant |
| `AGENT_MODEL` | `claude-opus-5-6` | Claude model the assistant uses |
| `FGA_API_URL` | `http://openfga:8080` | OpenFGA HTTP API |
| `DB_PATH` | `test.db` | SQLite file |
| `PORT` | `8080` | Backend port |
| `CORS_ORIGIN` | `http://localhost:3000` | Origin allowed to call the backend |
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | Backend URL used by the frontend |

The compose file passes only the first three to the backend.

## API

All routes except `/register`, `/login` and `/ping` need `Authorization: Bearer <token>`.

| Route | Purpose |
|---|---|
| `POST /register`, `POST /login` | Create an account, get a token (valid for one hour) |
| `POST /upload` | Upload a zip (field `file`; up to 10 MB and 500 entries) |
| `GET /resources` | Resources you can read |
| `GET /resources/:id/permissions` | Direct grants on a resource you own |
| `POST /agent` | Ask the assistant (`{"message": "..."}`) |
| `GET /proposals` | Your pending proposals |
| `POST /proposals/:id/approve`, `/reject` | Decide a proposal |

## Development

You need Go 1.27, Node.js 24 and Docker. The backend uses cgo, so a C compiler is needed.
To run without building the images:

```bash
docker compose up -d openfga
```

```bash
cd backend && JWT_SECRET="$(openssl rand -base64 48)" FGA_API_URL=http://localhost:8081 CGO_ENABLED=1 go run .
```

```bash
cd frontend && npm ci && npm run dev
```

### Checks

```bash
scripts/check.sh          # format, vet, tests, offline evals, typecheck
```

```bash
scripts/check.sh --full   # also govulncheck, npm audit, gitleaks
```

CI runs the full check and a production build of the frontend.

### Evals

Cases are in [`backend/evals/cases.json`](backend/evals/cases.json). By default a scripted model
plays them, so they are free, offline, and test the tools and permission checks rather than the
model. To grade the real model (this costs money):

```bash
cd backend && EVAL_LIVE=1 go test ./internal/agent -run TestEval -v
```

### Specs

Behaviour is specified in [`openspec/`](openspec/). The loop for changes, for people and coding
agents alike, is in [`AGENTS.md`](AGENTS.md).

## Known limits

- The compose OpenFGA keeps data in memory. After it restarts, upload again.
- Data created by earlier versions (`directory:<filename>` permissions) is not migrated.
- No login rate limit and no TLS. Do not expose this to the internet as it is.
