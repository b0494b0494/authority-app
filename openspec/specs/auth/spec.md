# auth

## Requirements

### Requirement: Restricted account names
The system SHALL accept usernames of 3-32 characters from `a-z A-Z 0-9 _ . -` and passwords of 8-72 bytes.

#### Scenario: Name that could alter an authorization object
- **WHEN** someone registers `*` or `bob#owner`
- **THEN** registration is refused

### Requirement: Signed sessions
The system SHALL sign tokens with a secret from `JWT_SECRET` of at least 32 bytes and SHALL NOT start without it.

#### Scenario: Forged or malformed token
- **WHEN** a request carries a malformed header or a token signed with another key
- **THEN** the response is 401

### Requirement: No default accounts
The system SHALL NOT create accounts by itself.
