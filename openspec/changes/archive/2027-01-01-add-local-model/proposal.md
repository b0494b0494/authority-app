# Allow a local model

## Why
Keep requests and file names on the machine, with no API cost.

## What
`AGENT_PROVIDER=ollama`, an optional compose service, and live evals for local models.
Ollama has an Anthropic-compatible API, so the agent loop and tools are unchanged.
