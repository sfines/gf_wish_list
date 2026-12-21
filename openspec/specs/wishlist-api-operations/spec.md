# wishlist-api-operations Specification

## Purpose

Keep the production wishlist experience on a verified API release and remove superseded infrastructure without losing user data or the ability to recover.

## Requirements

### Requirement: Verify the serving API release
An API release SHALL have a recorded image identifier and a passing deployed HTTP contract run against isolated data before it is accepted for production. Production API configuration and read-only checks SHALL confirm that the serving release matches the recorded build. The full fixture-writing contract SHALL NOT run against the production project.

#### Scenario: Candidate matches the serving build
- **WHEN** the candidate image passes the full contract on a deployed service with isolated test data and the production service reports the matching build with the required schema in place
- **THEN** the operator records the image, serving revision, contract result, and production health/version result as acceptance evidence

#### Scenario: Contract result or release identity is missing
- **WHEN** the contract fails, is skipped, or does not identify the same build as the intended production release
- **THEN** the release is not accepted and legacy retirement does not proceed

### Requirement: Verify the production frontend against the Go service
The production frontend SHALL use the verified Go API for wishlist requests, without falling back to the former endpoints. Operators SHALL verify the production browser flows using dedicated test accounts and disposable wishlists and preserve a compatible frontend and API rollback pair.

#### Scenario: Browser acceptance succeeds
- **WHEN** the operator checks the production build with dedicated fixtures
- **THEN** sign-up and sign-in work, the owner can create/edit/delete a wishlist and add/delete an item and select its image, an anonymous visitor can open the share link and claim/release the item, and a second user can follow/unfollow the list
- **AND** observed wishlist requests use the verified Go API rather than either retired endpoint

#### Scenario: Browser acceptance fails
- **WHEN** a required flow fails after a traffic change or the frontend targets an incompatible API
- **THEN** the operator stops the rollout, restores the known compatible pair, and repeats read-only production smoke checks before another promotion

### Requirement: Gate legacy retirement on stability and recoverability
Legacy endpoints and their backing store SHALL remain available for rollback until production acceptance, a recorded stable observation window, and a reviewed and rehearsed recovery plan are in place. Irreversible production changes SHALL require explicit operator approval after those checks.

#### Scenario: A retirement gate is missing
- **WHEN** a supported client still uses a legacy endpoint, the observation window has incomplete telemetry or unresolved regressions, or backup and restore evidence or approval is missing
- **THEN** the legacy functions and their table are not deleted

#### Scenario: Approved legacy retirement is complete
- **WHEN** the operator approves retirement after the gates pass and no active component depends on the legacy store
- **THEN** neither legacy function serves the wishlist API, the legacy-only table is gone, live Auth and wishlist data remain available, and previously issued share links still work through the Go-backed frontend
