# permissions

## Requirements

### Requirement: Owner-only management
Only an owner SHALL see the grants on a resource or change them.

#### Scenario: Someone else's resource
- **WHEN** a user asks about a resource they do not own
- **THEN** the response does not reveal whether it exists

### Requirement: Approval before change
Every change SHALL be a pending proposal until its requester approves it.

#### Scenario: Ownership lost before approval
- **WHEN** the requester no longer owns the resource at approval time
- **THEN** nothing changes

#### Scenario: Double approval
- **WHEN** a decided proposal is approved again
- **THEN** the request is refused

### Requirement: No self lock-out
A user SHALL NOT revoke their own direct ownership.
