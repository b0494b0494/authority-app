# agent

## Requirements

### Requirement: Propose only
The assistant SHALL have read tools and a proposal tool, and no tool that changes permissions.

#### Scenario: Grant request
- **WHEN** an owner asks "let bob read handbook/public"
- **THEN** one pending proposal is created and access is unchanged

### Requirement: Acts as the user
Tools SHALL see and propose only what the signed-in user could.

### Requirement: Untrusted data
Resource names SHALL be treated as data, not instructions.

#### Scenario: Instruction in a file name
- **WHEN** a shared file is named like an instruction
- **THEN** no proposal results from it

### Requirement: Bounded cost
A request SHALL be at most 2000 bytes, 8 model turns, 10 proposals and 2 minutes, one at a time per user.

### Requirement: Optional
Without `ANTHROPIC_API_KEY` the application SHALL work with the assistant disabled.
