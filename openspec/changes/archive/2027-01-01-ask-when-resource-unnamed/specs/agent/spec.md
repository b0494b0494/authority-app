# agent

## ADDED Requirements

### Requirement: Named resource
A proposal SHALL be made only for a resource whose name appears in the user's request.

#### Scenario: No resource named
- **WHEN** the request is "bob にも見せてあげて" and the model proposes a grant on handbook/public
- **THEN** no proposal is created and the model is told to ask

#### Scenario: Resource named
- **WHEN** the request names the resource, in any letter case or with its extension left out
- **THEN** the proposal is created
