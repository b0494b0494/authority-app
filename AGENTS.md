# Working on this repository (for coding agents and people)

Read `openspec/project.md` first. Behaviour is defined in `openspec/specs/`.

## Loop

1. For a behaviour change, write `openspec/changes/<name>/proposal.md` (why, what) and `tasks.md`, with the spec deltas.
2. Implement it, with a test for each new scenario.
3. Run `scripts/check.sh`. Fix what fails and run it again. Use `--full` before opening a pull request.
4. Update `openspec/specs/` and move the change folder to `openspec/changes/archive/<date>-<name>/`.

## When the assistant misbehaves

Add the request to `backend/evals/cases.json` first, so the failure is recorded, then fix the prompt,
tool description or check. `cd backend && EVAL_LIVE=1 go test ./internal/agent -run TestEval -v`
grades the real model. With Claude it costs money, so ask the owner before running it.

## Invariants

- The agent never applies a permission change. Only a user's approval does.
- Tools act as the signed-in user; the model never chooses whose permissions to use.
- `backend/model.fga`, `backend/model.json` and `backend/internal/authz/memory.go` change together.
- Never build paths or object ids from user input.
- No secrets in code, logs or commits.
