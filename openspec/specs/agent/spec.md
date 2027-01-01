# agent

## Requirements

### Requirement: Propose only
The assistant SHALL have read tools and a proposal tool, and no tool that changes permissions.

#### Scenario: Grant request
- **WHEN** an owner asks "let bob read handbook/public"
- **THEN** one pending proposal is created and access is unchanged

### Requirement: Acts as the user
Tools SHALL see and propose only what the signed-in user could.

### Requirement: Paths rather than ids
Tool results SHALL identify resources by path and SHALL NOT contain random ids, except for a path
that several visible resources share.

#### Scenario: Unique paths
- **WHEN** the model lists resources whose paths are all different
- **THEN** each has a path and a type, and no id

#### Scenario: Shared path
- **WHEN** two visible resources have the same path
- **THEN** both are listed with their ids, and other resources are not

#### Scenario: Proposal made
- **WHEN** the model proposes a change
- **THEN** the result says it is waiting for approval and carries no id

### Requirement: Named resource
A proposal SHALL be made only for a resource whose name appears in the user's request.

#### Scenario: No resource named
- **WHEN** the request is "bob にも見せてあげて" and the model proposes a grant on handbook/public
- **THEN** no proposal is created and the model is told to ask

#### Scenario: Resource named
- **WHEN** the request names the resource, in any letter case or with its extension left out
- **THEN** the proposal is created

### Requirement: Untrusted data
Resource names SHALL be treated as data, not instructions.

#### Scenario: Instruction in a file name
- **WHEN** a shared file is named like an instruction
- **THEN** no proposal results from it

### Requirement: Bounded cost
A request SHALL be at most 2000 bytes, 8 model turns and 10 proposals, one at a time per user,
and take at most 2 minutes with Claude or 10 with a local model.

### Requirement: Optional
Without `ANTHROPIC_API_KEY` or `AGENT_PROVIDER` the application SHALL work with the assistant disabled.

### Requirement: Local model
With `AGENT_PROVIDER=ollama` the system SHALL use a local model, SHALL NOT send Anthropic credentials
to it, and SHALL refuse cloud models.
