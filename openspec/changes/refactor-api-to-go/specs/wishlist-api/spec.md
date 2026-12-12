# Spec Delta

## Purpose

Defines the HTTP API the Wishlist front-end uses to manage wishlists, items, claims and follows, using standard HTTP methods, status codes and error formats, independent of the language or host that implements it.

## ADDED Requirements

### Requirement: Request authentication
The API SHALL identify the caller from a Supabase-issued bearer token in the `Authorization` header and SHALL reject requests to a protected route that carry no valid token with 401. Reading a wishlist by share token and claiming or releasing an item SHALL NOT require a user token.

#### Scenario: Missing token on a protected route
- **WHEN** a client calls `GET /wishlists` without an `Authorization` header
- **THEN** the API responds 401 and returns no data

#### Scenario: Expired or forged token
- **WHEN** a client sends a token that is expired or has an invalid signature
- **THEN** the API responds 401 and performs no database change

#### Scenario: Public routes need no token
- **WHEN** a client calls `GET /wishlists/shared/{token}` with no `Authorization` header
- **THEN** the API responds 200 with the wishlist

### Requirement: Ownership is enforced by the data layer
Mutations of a wishlist or its items, other than claiming, SHALL succeed only for the wishlist's owner, enforced by the database's row-level security rather than by API code alone.

#### Scenario: Non-owner edits a wishlist
- **WHEN** a signed-in user calls `PATCH /wishlists/{id}` for a wishlist owned by someone else
- **THEN** the API responds 403 or 404 and the wishlist is unchanged

### Requirement: Sign up
`POST /signup` SHALL create a Supabase Auth user from `email`, `password` and optional `name`, storing `name` as the full name, and respond 201 with only the new user's `id` and `email`. It SHALL NOT return a session or token.

#### Scenario: Successful sign up
- **WHEN** a client posts a new email, a valid password and a name
- **THEN** the API responds 201 with a body of exactly `id` and `email`, and the user can then sign in

#### Scenario: Email already registered
- **WHEN** a client signs up with an email that already exists
- **THEN** the API responds 409

#### Scenario: Invalid sign-up input
- **WHEN** a client posts a password that Supabase rejects as too weak
- **THEN** the API responds 422

### Requirement: List the caller's wishlists
`GET /wishlists` SHALL return `{ "wishlists": [...], "following": [...] }` where `wishlists` are the caller's own wishlists, newest first, and `following` are the wishlists the caller follows, each with its `items`.

#### Scenario: User with owned and followed wishlists
- **WHEN** an authenticated user who owns two wishlists and follows one calls `GET /wishlists`
- **THEN** `wishlists` has two entries ordered by `created_at` descending and `following` has one, each including its items

#### Scenario: New user
- **WHEN** a user with no wishlists calls `GET /wishlists`
- **THEN** the API responds 200 with `{ "wishlists": [], "following": [] }`

### Requirement: Create a wishlist
`POST /wishlists` SHALL create a wishlist owned by the caller from `name` and optional `description`, generate a unique `share_token`, and respond 201 with a `Location` header for the new wishlist and the wishlist, including an empty `items` array, as the body.

#### Scenario: Create succeeds
- **WHEN** an authenticated user posts `{ "name": "Birthday" }`
- **THEN** the API responds 201 with `Location: /wishlists/{id}` and a body with `id`, `share_token`, `user_id` and `items: []`

### Requirement: Read a wishlist
`GET /wishlists/{id}` and `GET /wishlists/shared/{token}` SHALL return the wishlist with its items. An id or token that does not match a wishlist, including a malformed id, SHALL yield 404.

#### Scenario: Read by share token
- **WHEN** any client calls `GET /wishlists/shared/{valid token}`
- **THEN** the API responds 200 with the wishlist and its items

#### Scenario: Unknown or malformed id
- **WHEN** a client requests an id that does not exist or is not a UUID
- **THEN** the API responds 404

### Requirement: Update a wishlist
`PATCH /wishlists/{id}` SHALL change only the supplied `name` and `description` and respond 200 with the updated wishlist. A body with no recognised field, or with any other field such as `id`, `user_id` or `share_token`, SHALL be rejected with 422 and change nothing.

#### Scenario: Owner renames
- **WHEN** the owner patches `{ "name": "New" }`
- **THEN** the API responds 200 with `name` equal to `New`

#### Scenario: Read-only field supplied
- **WHEN** the owner patches `{ "share_token": "x" }`
- **THEN** the API responds 422 and the share token is unchanged

### Requirement: Share a wishlist
`PUT /wishlists/{id}/share` SHALL respond 200 with the wishlist, including its `share_token` and `items`, creating a unique token only when the owner asks and the wishlist has none (wishlists created before share tokens existed). A token that exists SHALL never be replaced. Only the owner SHALL succeed, enforced by row-level security.

#### Scenario: Wishlist without a token
- **WHEN** the owner of a wishlist that has no `share_token` calls `PUT /wishlists/{id}/share`
- **THEN** the API responds 200 with a non-empty `share_token` and `GET /wishlists/shared/{token}` with no `Authorization` header responds 200 with that wishlist

#### Scenario: Asking again keeps the token
- **WHEN** the owner calls `PUT /wishlists/{id}/share` twice, or on a wishlist created with a token
- **THEN** every response carries the same `share_token`

#### Scenario: Someone else's wishlist
- **WHEN** a signed-in user who does not own the wishlist calls `PUT /wishlists/{id}/share`
- **THEN** the API responds 403 if they can read the wishlist (it is already shared) or 404 if they cannot, and a wishlist without a token still has none

#### Scenario: Not signed in, or unknown wishlist
- **WHEN** a client calls `PUT /wishlists/{id}/share` without a user token, or a user calls it for an id that does not exist or is not a UUID
- **THEN** the API responds 401, or 404 respectively, and nothing is created

#### Scenario: Other methods
- **WHEN** a client calls `POST /wishlists/{id}/share`
- **THEN** the API responds 405 with `Allow` listing `PUT`

### Requirement: Delete a wishlist
`DELETE /wishlists/{id}` SHALL delete the wishlist and its items and respond 204 with no body; a later request for it SHALL yield 404.

#### Scenario: Owner deletes
- **WHEN** the owner calls `DELETE /wishlists/{id}`
- **THEN** the API responds 204 with an empty body and `GET /wishlists/{id}` then responds 404

### Requirement: Add an item
`POST /wishlists/{id}/items` SHALL create an item from `url`, `description`, `title` (default `New Item`), `image_url` and `image_urls`, and respond 201 with a `Location` header and the item. Field names SHALL match those in responses.

#### Scenario: Title defaulting
- **WHEN** the owner posts an item with no `title`
- **THEN** the API responds 201 and the item's `title` is `New Item`

#### Scenario: Image fields persisted
- **WHEN** the owner posts `image_url` and `image_urls`
- **THEN** the returned item has the same `image_url` and `image_urls`

### Requirement: Update an item
`PATCH /wishlists/{id}/items/{itemId}` SHALL change only the supplied fields among `title`, `url`, `description`, `image_url` and `image_urls` and respond 200 with the item. Selecting an item's image is done with this route. Any other field SHALL be rejected with 422.

#### Scenario: Partial update
- **WHEN** the owner patches only `{ "title": "Socks" }`
- **THEN** the item's `title` changes and its other fields are unchanged

#### Scenario: Select an image
- **WHEN** the owner patches `{ "image_url": "https://example.com/a.jpg" }`
- **THEN** the returned item has that `image_url`

### Requirement: Delete an item
`DELETE /wishlists/{id}/items/{itemId}` SHALL delete the item and respond 204 with no body.

#### Scenario: Owner deletes an item
- **WHEN** the owner calls `DELETE /wishlists/{id}/items/{itemId}`
- **THEN** the API responds 204 and the item no longer appears in the wishlist

### Requirement: Items belong to their wishlist
Every item route SHALL act only on an item that belongs to the wishlist named in the path; otherwise it SHALL respond 404 and change nothing.

#### Scenario: Mismatched wishlist id
- **WHEN** the owner of wishlists A and B calls `DELETE /wishlists/{A}/items/{item of B}`
- **THEN** the API responds 404 and the item still exists

### Requirement: Claim an item
`PUT /wishlists/{id}/items/{itemId}/claim` SHALL mark the item claimed and `DELETE` on the same URL SHALL release it, each responding 200 with the item and changing only `claimed`. Both SHALL be idempotent and SHALL NOT require a user token. Any request body SHALL be ignored.

#### Scenario: Visitor claims an item
- **WHEN** a client calls `PUT .../claim`
- **THEN** the API responds 200 and the item has `claimed: true`

#### Scenario: Visitor releases a claim
- **WHEN** a client calls `DELETE .../claim`
- **THEN** the API responds 200 and the item has `claimed: false`

#### Scenario: Repeating a claim
- **WHEN** a client calls `PUT .../claim` twice
- **THEN** both responses are 200 and the item stays claimed

#### Scenario: Claim cannot change other fields
- **WHEN** a non-owner calls `PUT .../claim` with a body containing `title`
- **THEN** the item's other fields are unchanged

### Requirement: Follow and unfollow a wishlist
`PUT /wishlists/{id}/follow` SHALL make the caller a follower and `DELETE` SHALL remove that follow, each idempotent and responding 204; `GET` SHALL return `{ "is_following": boolean }`. A user SHALL never have more than one follow per wishlist.

#### Scenario: Follow then status
- **WHEN** an authenticated user calls `PUT /wishlists/{id}/follow` and then `GET`
- **THEN** the PUT responds 204 and the GET responds `{ "is_following": true }`

#### Scenario: Following twice
- **WHEN** a user calls `PUT /wishlists/{id}/follow` twice
- **THEN** both respond 204 and the user follows the wishlist once

#### Scenario: Unfollowing when not following
- **WHEN** a user calls `DELETE /wishlists/{id}/follow` without following
- **THEN** the API responds 204

### Requirement: Methods are used and enforced correctly
A request to a known path with an unsupported method SHALL receive 405 with an `Allow` header listing the supported methods, and a request to an unknown path SHALL receive 404.

#### Scenario: Wrong verb
- **WHEN** a client calls `POST /wishlists/{id}/follow`
- **THEN** the API responds 405 with `Allow` listing `GET, PUT, DELETE`

#### Scenario: Unknown route
- **WHEN** a client calls a path the API does not define
- **THEN** the API responds 404

### Requirement: Request validation
A request body that is not valid JSON SHALL yield 400, a body sent with a media type other than `application/json` SHALL yield 415, and a body with a missing or invalid field SHALL yield 422 with a `detail` naming the field.

#### Scenario: Malformed JSON
- **WHEN** a client posts `{` to `POST /wishlists`
- **THEN** the API responds 400

#### Scenario: Wrong media type
- **WHEN** a client posts a `text/plain` body to `POST /wishlists`
- **THEN** the API responds 415

#### Scenario: Missing required field
- **WHEN** a client posts `{}` to `POST /wishlists`
- **THEN** the API responds 422 and `detail` mentions `name`

### Requirement: Item URLs are web URLs
The item members `url`, `image_url` and every entry of `image_urls` SHALL be absolute `http` or `https` URLs with a host, or empty/null to clear them. Any other value (for example `javascript:`, `data:`, `vbscript:`, `file:`, a relative or scheme-relative URL, or one with surrounding whitespace) SHALL yield 422 on both create and update, and nothing SHALL be stored. Item links are shown to every visitor of a shared wishlist, so a stored script URL would run in a visitor's session.

#### Scenario: Script URL on create
- **WHEN** an owner posts an item whose `url` is `javascript:alert(1)`
- **THEN** the API responds 422 naming `url` and the item is not created

#### Scenario: Script URL on update
- **WHEN** an owner patches an item with `image_urls` containing `data:text/html,x`
- **THEN** the API responds 422 and the item is unchanged

### Requirement: Success response conventions
Successful responses with a body SHALL use `Content-Type: application/json`, 204 responses SHALL have no body, every non-preflight response SHALL carry `Cache-Control: no-store`, and every response SHALL carry `X-Content-Type-Options: nosniff`.

#### Scenario: Cache headers
- **WHEN** a client calls `GET /wishlists`
- **THEN** the response has `Content-Type: application/json`, `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`

### Requirement: Logs never contain capabilities
The request log SHALL record the matched route template (for example `/wishlists/shared/{token}`), never the raw request path, and SHALL record `unmatched` for paths that match no route. A share token is a bearer capability and a path may contain arbitrary client-chosen text.

#### Scenario: Share-link read is logged without its token
- **WHEN** a visitor calls `GET /wishlists/shared/abc123`
- **THEN** the log line has `path=/wishlists/shared/{token}` and the string `abc123` appears nowhere in the log

### Requirement: Errors use RFC 9457 problem details
Every error response SHALL have media type `application/problem+json` and a body that is an RFC 9457 problem details object with `type`, `title`, `status` (equal to the HTTP status), `detail` and `instance`. The body SHALL NOT contain raw database, Supabase or stack-trace text.

#### Scenario: Missing token
- **WHEN** a client calls `GET /wishlists` without credentials
- **THEN** the API responds 401 with `Content-Type: application/problem+json` and a body whose `status` is 401 and whose `title`, `detail` and `instance` are non-empty strings

#### Scenario: Internal failure is not leaked
- **WHEN** the database raises an unexpected error
- **THEN** the API responds 500 with a generic `detail` that contains none of the database error text, and the same `instance` value appears in the server log next to the underlying error

### Requirement: Temporary failures carry a retry interval
When a request fails for a temporary reason, the API SHALL respond 503 (dependency unavailable) or 429 (rate limited) with a `Retry-After` header in whole seconds and a `retry_after` member of the same integer value in the problem details body.

#### Scenario: Database unreachable
- **WHEN** the database cannot be reached while serving `GET /wishlists`
- **THEN** the API responds 503 with `Retry-After: 30` and a body containing `"retry_after": 30`, `status` 503 and the type `https://wishlist.goodandfine.com/problems/unavailable`

#### Scenario: Sign-up rate limited upstream
- **WHEN** Supabase Auth rate-limits a `POST /signup`
- **THEN** the API responds 429 with a positive `Retry-After` and matching `retry_after`, using Supabase's interval when it provides one

### Requirement: CORS conventions
Every response SHALL carry CORS headers permitting the methods `GET`, `POST`, `PUT`, `PATCH`, `DELETE` and `OPTIONS` and the request headers `authorization`, `x-client-info`, `apikey` and `content-type`, SHALL expose `Retry-After`, and `OPTIONS` requests SHALL succeed without authentication.

#### Scenario: Preflight for a mutating method
- **WHEN** a browser sends `OPTIONS /wishlists/{id}` with `Access-Control-Request-Method: PATCH` and an `Origin`
- **THEN** the API responds with a 2xx status, `Access-Control-Allow-Methods` including `PATCH`, and no auth requirement

#### Scenario: Retry-After readable by the browser
- **WHEN** a cross-origin request receives a 503
- **THEN** the response's `Access-Control-Expose-Headers` includes `Retry-After`
