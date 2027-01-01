# Hide resource ids from the model

## Why
Small models copy random ids badly. In an eval-local run `qwen3:1.7b` read the grants of
`handbook/public` by path, then proposed the revoke with the id of `handbook/public/guide.md`.
The ids are also new on every run, so temperature 0 could not make a run repeatable.

## What
`list_resources` identifies resources by path, and gives an id only for paths that several visible
resources share. It no longer returns `parent_id`, and `propose_change` no longer returns the
proposal id. The tools still accept ids.
