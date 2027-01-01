## ADDED Requirements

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
