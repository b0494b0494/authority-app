# Authority App

Upload a directory tree as a zip and manage who can read, write or own each part, with OpenFGA.
An assistant (Claude or a local model) turns requests in plain language into permission proposals.

- Backend: Go, Gin, GORM (SQLite), OpenFGA, Anthropic Go SDK (also used for Ollama)
- Frontend: Next.js, React, Material UI
- Conventions: specs describe current behaviour; changes are proposed under `changes/` (see `/AGENTS.md`)
