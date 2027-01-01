# Add a permission assistant and fix vulnerabilities

## Why
Permissions could only be created by uploading, and the app had serious holes: a hard-coded JWT key,
a default account with a known password, zip extraction outside the target folder, directory ids taken
from file names (so uploading the same name made you a co-owner), a panic on short headers, and
vulnerable dependencies.

## What
- Approval-gated assistant, resource and proposal APIs
- Security fixes and dependency upgrades
- Specs, tests, evals, check script, CI

## Decisions
- The agent loop runs in the backend on the Messages API: tools need local OpenFGA and the signed-in
  user, and the harness should be testable offline.
- Proposals instead of a "confirm" tool: the model has no way to apply a change.
- Breaking: existing `directory:<filename>` tuples are not migrated; upload again.
