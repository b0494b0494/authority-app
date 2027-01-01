# resources

## Requirements

### Requirement: Upload records structure only
The system SHALL record the tree of an uploaded zip without extracting it, up to 10 MB and 500 entries.

#### Scenario: Unsafe entry
- **WHEN** an entry is absolute, contains `..`, a backslash or a control character
- **THEN** the whole upload is refused

### Requirement: Unique identity
Each upload SHALL create new resources with random ids, owned by the uploader.

#### Scenario: Same file name as another user
- **WHEN** two users upload `docs.zip`
- **THEN** neither gains access to the other's directory

### Requirement: Inheritance
A grant on a directory SHALL apply to everything under it, and owner SHALL imply writer, writer reader.

### Requirement: Visibility
The system SHALL list only resources the user can read.
