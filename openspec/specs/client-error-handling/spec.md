# client-error-handling Specification

## Purpose

Defines how the web front-end interprets API errors, honors server-provided retry intervals, and tells the user what happened, so temporary outages are handled politely instead of failing with a fixed message.

## Requirements

### Requirement: Client understands problem details
For any non-2xx API response the client SHALL raise an error exposing the problem's `status`, `title`, `detail`, `type`, `instance` and retry interval, and SHALL use `detail` (falling back to `title`) as the error message. It SHALL also cope with a non-JSON error body, such as an HTML 502 from a proxy, and with 204 responses that have no body.

#### Scenario: Problem details body
- **WHEN** the API returns 404 with a problem details body whose `detail` is "Wishlist not found"
- **THEN** the raised error has `status` 404 and message "Wishlist not found"

#### Scenario: No-content success
- **WHEN** a `DELETE` returns 204 with an empty body
- **THEN** the call resolves without trying to parse JSON

#### Scenario: Non-JSON body
- **WHEN** a proxy returns 502 with an HTML body
- **THEN** the raised error has status 502 and a generic message derived from the status

### Requirement: Client honors the retry interval
When an error carries a retry interval, read from the `retry_after` body member or else the `Retry-After` header (seconds or HTTP-date), the client SHALL NOT send any API request until that interval has elapsed. It SHALL automatically retry idempotent requests (GET, PUT, DELETE) after the interval, at most twice and only when the interval is 30 seconds or less, and SHALL NOT automatically retry other requests.

#### Scenario: Safe request retried after the interval
- **WHEN** a `GET /wishlists` returns 503 with `Retry-After: 2` and a retry would succeed
- **THEN** the client sends no request for 2 seconds, then retries once and returns the successful result to the caller

#### Scenario: Interval too long to wait
- **WHEN** a GET returns 429 with `Retry-After: 120`
- **THEN** the client does not retry and raises an error exposing a retry interval of 120 seconds

#### Scenario: Idempotent write retried
- **WHEN** a `PUT` to follow a wishlist returns 503 with `Retry-After: 1`
- **THEN** the client waits 1 second and retries once

#### Scenario: Non-idempotent request is not retried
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

### Requirement: Client uses the API's standard methods and field names
The client SHALL claim an item with `PUT` and release it with `DELETE` on the item's `/claim` URL, follow a wishlist with `PUT` and unfollow with `DELETE` on its `/follow` URL, select an item's image with `PATCH` of `image_url` on the item, and send and read item images only as `image_url` and `image_urls`.

#### Scenario: Claim and release
- **WHEN** the user marks an item as purchased and then available again
- **THEN** the client sends `PUT` then `DELETE` to `/wishlists/{id}/items/{itemId}/claim` and shows the returned item

#### Scenario: Follow
- **WHEN** the user follows a wishlist
- **THEN** the client sends `PUT /wishlists/{id}/follow`

#### Scenario: Item image fields
- **WHEN** the user adds an item with a fetched image
- **THEN** the request body contains `image_url` and `image_urls` and no `ogImageUrl`

### Requirement: API base URL is configured explicitly
The client SHALL take the API base URL from the `VITE_API_URL` build setting, defaulting to `http://127.0.0.1:8080` only when running on localhost, and SHALL NOT fall back to the legacy Supabase Edge Function URL.

#### Scenario: Production build
- **WHEN** the app runs on a non-local host
- **THEN** requests go to `VITE_API_URL`, and the app reports a clear configuration error if it is unset
