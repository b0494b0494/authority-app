# Ask when the request names no resource

## Why
Asked "bob にも見せてあげて" (let bob see it too), `qwen3:1.7b` picks a resource and proposes a grant
instead of asking, although the system prompt says to ask. Runs that passed the eval did so only
because the resource it picked happened not to be the user's.

## What
`propose_change` is refused unless the user's message contains the resource's name (the last part of
its path, with or without extension; case and Unicode form are ignored). The refusal tells the model
to ask which one is meant.

Applies to every provider. A request that only describes a resource ("the salary file" for
`salaries.csv`) now gets a question back, and the user sends a new request that names it.
Approval is still what protects access; this keeps guesses out of the approval list.
