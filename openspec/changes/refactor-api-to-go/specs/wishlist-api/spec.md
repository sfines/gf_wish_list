# Spec Delta

## Purpose

Defines the HTTP API the Wishlist front-end uses to manage wishlists, items, claims, images and follows, independent of the language or host that implements it.

## ADDED Requirements

### Requirement: Request authentication
The API SHALL identify the caller from a Supabase-issued bearer token in the `Authorization` header and SHALL reject requests that need an identity but carry no valid token with HTTP 401.

#### Scenario: Missing token on an authenticated route
- **WHEN** a client calls `GET /wishlists` without an `Authorization` header
- **THEN** the API responds 401 with body `{ "error": <message> }` and returns no data

#### Scenario: Expired or forged token
- **WHEN** a client sends a token that is expired or has an invalid signature
- **THEN** the API responds 401 and performs no database change

### Requirement: Ownership is enforced by the data layer
Mutations of a wishlist or its items SHALL succeed only for the wishlist's owner, enforced by the database's row-level security rather than by API code alone.

#### Scenario: Non-owner edits a wishlist
- **WHEN** a signed-in user calls `PATCH /wishlists/:id` for a wishlist owned by someone else
- **THEN** the API responds with an error and the wishlist is unchanged

### Requirement: Sign up
`POST /signup` SHALL create a Supabase Auth user from `email`, `password` and `name`, storing `name` as the user's full name, and SHALL return the Supabase sign-up result.

#### Scenario: Successful sign up
- **WHEN** a client posts a new email, a valid password and a name
- **THEN** the API responds 200 with the Supabase sign-up payload

#### Scenario: Rejected sign up
- **WHEN** Supabase rejects the sign-up, for example because the email is already registered
- **THEN** the API responds with a non-2xx status and `{ "error": <Supabase message> }`

### Requirement: List the caller's wishlists
`GET /wishlists` SHALL return `{ "wishlists": [...], "following": [...] }` where `wishlists` are the caller's own wishlists, newest first, and `following` are the wishlists the caller follows, each with its `items`.

#### Scenario: User with owned and followed wishlists
- **WHEN** an authenticated user who owns two wishlists and follows one calls `GET /wishlists`
- **THEN** `wishlists` has two entries ordered by `created_at` descending and `following` has one, each including its items

#### Scenario: New user
- **WHEN** a user with no wishlists calls `GET /wishlists`
- **THEN** the API responds 200 with `{ "wishlists": [], "following": [] }`

### Requirement: Create a wishlist
`POST /wishlists` SHALL create a wishlist owned by the caller with the given `name` and optional `description`, generate a unique `share_token`, and return the wishlist with an empty `items` array.

#### Scenario: Create succeeds
- **WHEN** an authenticated user posts `{ "name": "Birthday" }`
- **THEN** the API responds 200 with the new wishlist including `id`, `share_token`, `user_id` and `items: []`

### Requirement: Read a wishlist
`GET /wishlists/:id` and `GET /wishlists/shared/:token` SHALL return the wishlist with its items, the latter looked up by share token without requiring the caller to own it.

#### Scenario: Read by share token
- **WHEN** any client with the anon key calls `GET /wishlists/shared/<valid token>`
- **THEN** the API responds 200 with the wishlist and its items

#### Scenario: Unknown wishlist
- **WHEN** a client requests an id or token that does not exist
- **THEN** the API responds 404 with `{ "error": <message> }`

### Requirement: Update and delete a wishlist
`PATCH /wishlists/:id` SHALL apply the supplied fields and return the updated wishlist; `DELETE /wishlists/:id` SHALL delete the wishlist and its items and return `{ "success": true }`.

#### Scenario: Owner renames
- **WHEN** the owner patches `{ "name": "New" }`
- **THEN** the API returns the wishlist with `name` equal to `New`

#### Scenario: Owner deletes
- **WHEN** the owner calls `DELETE /wishlists/:id`
- **THEN** the API returns `{ "success": true }` and the wishlist and its items no longer exist

### Requirement: Add an item
`POST /wishlists/:id/items` SHALL create an item from `url`, `description`, `title` (default `New Item`), `ogImageUrl` (stored as `image_url`) and `image_urls`, and return the created item.

#### Scenario: Title defaulting
- **WHEN** the owner posts an item with no `title`
- **THEN** the created item's `title` is `New Item`

#### Scenario: Image fields persisted
- **WHEN** the owner posts `ogImageUrl` and `image_urls`
- **THEN** the returned item has matching `image_url` and `image_urls`

### Requirement: Update and delete an item
`PATCH /wishlists/:id/items/:itemId` SHALL change only the fields present in the body (`title`, `url`, `description`, `ogImageUrl`, `image_urls`) and return the item; `DELETE` SHALL remove it and return `{ "success": true }`.

#### Scenario: Partial update
- **WHEN** the owner patches only `{ "title": "Socks" }`
- **THEN** the item's `title` changes and its other fields are unchanged

### Requirement: Claim an item
`PATCH /wishlists/:id/items/:itemId/claim` SHALL set the item's `claimed` flag from the body's `claimed` boolean and return the updated item, so visitors can mark gifts as purchased.

#### Scenario: Visitor claims an item
- **WHEN** a client calls the claim route with `{ "claimed": true }`
- **THEN** the returned item has `claimed: true`

#### Scenario: Visitor releases a claim
- **WHEN** a client calls the claim route with `{ "claimed": false }`
- **THEN** the returned item has `claimed: false`

#### Scenario: Claim cannot change other fields
- **WHEN** a non-owner calls the claim route with a body that also contains `title` or `url`
- **THEN** only `claimed` changes and the other fields are unchanged

### Requirement: Select an item image
`PATCH /wishlists/:id/items/:itemId/image` SHALL set the item's `image_url` to the body's `imageUrl` and return `{ "wishlist": <wishlist with items> }`.

#### Scenario: Image selected
- **WHEN** the owner patches `{ "imageUrl": "https://example.com/a.jpg" }`
- **THEN** the response's wishlist contains that item with `image_url` equal to the new URL

### Requirement: Follow and unfollow a wishlist
`POST /wishlists/:id/follow` SHALL make the caller a follower; `DELETE` SHALL remove that follow and return `{ "success": true }`; `GET` SHALL return `{ "is_following": boolean }`. A user SHALL NOT follow the same wishlist twice.

#### Scenario: Follow then status
- **WHEN** an authenticated user follows a wishlist and then calls `GET /wishlists/:id/follow`
- **THEN** the response is `{ "is_following": true }`

#### Scenario: Duplicate follow
- **WHEN** a user follows a wishlist they already follow
- **THEN** the API responds with an error and the follow count is unchanged

### Requirement: Errors use RFC 9457 problem details
Every error response SHALL have media type `application/problem+json` and a body that is an RFC 9457 problem details object with `type`, `title`, `status` (equal to the HTTP status), `detail` and `instance`. The body SHALL NOT contain raw database, Supabase or stack-trace text.

#### Scenario: Missing token
- **WHEN** a client calls `GET /wishlists` without credentials
- **THEN** the API responds 401 with `Content-Type: application/problem+json` and a body whose `status` is 401 and whose `title`, `detail` and `instance` are non-empty strings

#### Scenario: Unknown wishlist
- **WHEN** a client requests a wishlist id that does not exist
- **THEN** the API responds 404 as problem details with `status` 404

#### Scenario: Internal failure is not leaked
- **WHEN** the database raises an unexpected error
- **THEN** the API responds 500 with a generic `detail` that contains none of the database error text, and the same `instance` value appears in the server log next to the underlying error

#### Scenario: Unknown route
- **WHEN** a client calls a path or method the API does not define
- **THEN** the API responds 404 as problem details

### Requirement: Temporary failures carry a retry interval
When a request fails for a temporary reason, the API SHALL respond 503 (dependency unavailable) or 429 (rate limited) with a `Retry-After` header in whole seconds and a `retry_after` member of the same integer value in the problem details body.

#### Scenario: Database unreachable
- **WHEN** the database cannot be reached while serving `GET /wishlists`
- **THEN** the API responds 503 with `Retry-After: 30` and a body containing `"retry_after": 30`, `status` 503 and the type `https://wishlist.goodandfine.com/problems/unavailable`

#### Scenario: Sign-up rate limited upstream
- **WHEN** Supabase Auth rate-limits a `POST /signup`
- **THEN** the API responds 429 with a positive `Retry-After` and matching `retry_after`, using Supabase's interval when it provides one

### Requirement: CORS conventions
Every response SHALL carry the CORS headers the browser needs for `authorization`, `x-client-info`, `apikey` and `content-type`, SHALL expose `Retry-After` through `Access-Control-Expose-Headers`, and `OPTIONS` requests SHALL succeed without authentication.

#### Scenario: Preflight
- **WHEN** a browser sends `OPTIONS /wishlists` with an `Origin` header
- **THEN** the API responds 200 with the CORS headers and no auth requirement

#### Scenario: Retry-After readable by the browser
- **WHEN** a cross-origin request receives a 503
- **THEN** the response's `Access-Control-Expose-Headers` includes `Retry-After`
