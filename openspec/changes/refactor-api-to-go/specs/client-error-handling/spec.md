# Spec Delta

## Purpose

Defines how the web front-end interprets API errors, honors server-provided retry intervals, and tells the user what happened, so temporary outages are handled politely instead of failing with a fixed message.

## ADDED Requirements

### Requirement: Client understands problem details
For any non-2xx API response the client SHALL raise an error exposing the problem's `status`, `title`, `detail`, `type`, `instance` and retry interval, and SHALL use `detail` (falling back to `title`) as the error message. It SHALL still understand a legacy `{ "error": string }` body and a non-JSON body.

#### Scenario: Problem details body
- **WHEN** the API returns 404 with a problem details body whose `detail` is "Wishlist not found"
- **THEN** the raised error has `status` 404 and message "Wishlist not found"

#### Scenario: Legacy error body
- **WHEN** the legacy backend returns 400 with `{ "error": "boom" }`
- **THEN** the raised error has status 400 and message "boom"

#### Scenario: Non-JSON body
- **WHEN** a proxy returns 502 with an HTML body
- **THEN** the raised error has status 502 and a generic message derived from the status

### Requirement: Client honors the retry interval
When an error carries a retry interval, read from the `retry_after` body member or else the `Retry-After` header (seconds or HTTP-date), the client SHALL NOT send any API request until that interval has elapsed. It SHALL automatically retry idempotent requests (GET, DELETE) after the interval, at most twice and only when the interval is 30 seconds or less, and SHALL NOT automatically retry other requests.

#### Scenario: Safe request retried after the interval
- **WHEN** a `GET /wishlists` returns 503 with `Retry-After: 2` and a retry would succeed
- **THEN** the client sends no request for 2 seconds, then retries once and returns the successful result to the caller

#### Scenario: Interval too long to wait
- **WHEN** a GET returns 429 with `Retry-After: 120`
- **THEN** the client does not retry and raises an error exposing a retry interval of 120 seconds

#### Scenario: Mutation is not retried
- **WHEN** a `POST` to add an item returns 503 with `Retry-After: 10`
- **THEN** the client does not resend the request and raises an error exposing a retry interval of 10 seconds

#### Scenario: Cooldown blocks early requests
- **WHEN** the user triggers an add-item request 3 seconds after a 503 with `Retry-After: 10`
- **THEN** no network request is sent and the raised error exposes the remaining 7 seconds

#### Scenario: HTTP-date interval
- **WHEN** a 503 carries `Retry-After` as an HTTP-date 5 seconds in the future and no `retry_after` member
- **THEN** the client treats the interval as about 5 seconds

### Requirement: User is told the reason and the wait
When an API action fails, the UI SHALL show the problem's `detail` and, if a retry interval is known, the text "Try again in N seconds", instead of a fixed generic message.

#### Scenario: Add item during an outage
- **WHEN** adding an item fails with 503 and `Retry-After: 10`
- **THEN** the user sees a toast containing the problem detail and "Try again in 10 seconds"

#### Scenario: Non-API error
- **WHEN** an action fails with an error that is not an API error
- **THEN** the UI shows the existing generic message for that action
