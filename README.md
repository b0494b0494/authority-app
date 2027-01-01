# Authority App

File and directory permissions with [OpenFGA](https://openfga.dev/), plus an assistant that turns
plain-language requests into permission changes **that you approve before they apply**.

Built with Go (Gin, GORM, SQLite), Next.js (React, Material UI), OpenFGA, and Claude or a local model.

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
    participant LLM as Model (Claude or local)
    participant FGA as OpenFGA
    User->>App: "Let bob read handbook/public"
    App->>LLM: request and tool definitions
    loop until the model answers without a tool call (at most 8 turns)
        LLM->>App: list_resources, get_permissions or propose_change
        App->>FGA: check what the user may read or owns
        Note over App: propose_change only saves a pending proposal
        App-->>LLM: tool result or error
    end
    LLM-->>App: reply
    App-->>User: reply and pending proposals
    User->>App: Approve or Reject
    opt Approve
        App->>FGA: check ownership and current grants again
        App->>FGA: write or delete the grant
    end
```

The model has no tool that changes permissions, and its tools act only as the signed-in user.
It proposes a change only for a directory or file your request names, so that a guess is not offered
for approval: say `guide` or `guide.md`, not "that file".
A request is limited to 2000 bytes, 8 model turns, 10 proposals and 2 minutes (10 minutes with a
local model). Each user can run one request at a time.

Only direct grants can be revoked. If access is inherited from a parent directory you own, the
assistant is told which one. Revoking there also removes access to everything else under it.

With Claude, your request and the names of resources you can read are sent to the Claude API,
which is billed to your API account. With a [local model](#local-model) they stay on your machine.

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
Usernames are 3-32 characters of `a-z`, `A-Z`, `0-9`, `_`, `.` and `-`; passwords are 8-72 bytes.

## Local model

You can run the assistant on [Ollama](https://ollama.com/) instead of Claude, with no API key.
Set `AGENT_PROVIDER=ollama` in `.env`, then:

```bash
docker compose --profile local-llm up --build -d
```

```bash
docker compose exec ollama ollama pull qwen3:1.7b
```

The first start downloads the Ollama image (about 2.6 GB on arm64) and the model (about 1.4 GB).

Expect slow answers: Docker on macOS cannot use the GPU, so the model runs on the CPU (limited to
4 cores). Give Docker at least 6 GB of memory. A small model also picks tools less reliably than
Claude. Nothing is applied without your approval, but read each proposal before approving it.
Use `AGENT_MODEL` to try a larger model.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `JWT_SECRET` | required | Signs login tokens; at least 32 bytes |
| `ANTHROPIC_API_KEY` | none | Enables the assistant with Claude |
| `AGENT_PROVIDER` | `anthropic` if a key is set | `anthropic` or `ollama` |
| `AGENT_MODEL` | `claude-opus-5-6` or `qwen3:1.7b` | Model the assistant uses |
| `OLLAMA_URL` | `http://ollama:11434` | Ollama server |
| `FGA_API_URL` | `http://openfga:8080` | OpenFGA HTTP API |
| `DB_PATH` | `test.db` | SQLite file |
| `PORT` | `8080` | Backend port |
| `CORS_ORIGIN` | `http://localhost:3000` | Origin allowed to call the backend |
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | Backend URL used by the frontend |

The compose file passes only the first four to the backend.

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

You need Go 1.27, Node.js 24 or later, and Docker. The backend uses cgo, so a C compiler is needed.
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

To grade a local model, which is free but slow:

```bash
cd backend && EVAL_LIVE=1 AGENT_PROVIDER=ollama OLLAMA_URL=http://localhost:11434 go test ./internal/agent -run TestEval -v -timeout 60m
```

To run that without using your own machine, start the `eval-local` workflow from the Actions tab.

### Specs

Behaviour is specified in [`openspec/`](openspec/). The loop for changes, for people and coding
agents alike, is in [`AGENTS.md`](AGENTS.md).

## Project layout

| Path | Contents |
|---|---|
| `backend/internal/agent` | Agent loop, tools, model providers, evals |
| `backend/internal/service` | Accounts, uploads, permissions and proposals |
| `backend/internal/authz` | OpenFGA client and its in-memory stand-in for tests |
| `backend/internal/api` | HTTP routes |
| `frontend/src/app` | Next.js UI |
| `openspec` | Specs and change records |
| `scripts/check.sh` | The check that you and CI run |

## Dependency updates

Dependabot proposes updates weekly, and CI runs on each one.

## Known limits

- The compose OpenFGA keeps data in memory. After it restarts, upload again.
- Data created by earlier versions (`directory:<filename>` permissions) is not migrated.
- No login rate limit and no TLS. Do not expose this to the internet as it is.
