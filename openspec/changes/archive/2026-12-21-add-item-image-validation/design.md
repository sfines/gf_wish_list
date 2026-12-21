# Design

## Context

See `proposal.md` for motivation and `specs/wishlist-items/spec.md` for the required behavior. This design is a backfill: it records how the already-implemented behavior works rather than proposing new code.

Each wishlist item in [`WishlistView`](../../../src/components/WishlistView.tsx) renders its preview through the shared [`ImageWithFallback`](../../../src/components/figma/ImageWithFallback.tsx) component, which [`ImageSelectionCarousel`](../../../src/components/ImageSelectionCarousel.tsx) also uses. The item's `image_url` is chosen when the item is added or edited; fetching candidate images is outside this change.

## Goals / Non-Goals

**Goals:** Keep the item preview behavior in one reusable component; make missing and broken images degrade to a predictable placeholder without hiding item details; give every rendered preview usable alternative text.

**Non-goals:** Changing how candidate images are fetched (Open Graph proxies, RapidAPI), how `image_url` and `image_urls` are stored, the Go API contract, or the image-selection carousel's own states.

## Decisions needed

None. The decisions below describe existing behavior already reconciled in the delta spec.

## Decisions

1. **One fallback component, not per-view logic.** `ImageWithFallback` takes standard `<img>` props. It renders the image when `src` is present and switches to a “No Image” placeholder when `src` is empty or the browser fires `onError`. It clears the error state whenever `src` changes, so selecting a new image retries rendering. *Alternatives:* inline error handling in each view (duplicated and drifts between views); hiding the failed image entirely (leaves an unexplained gap, which the old spec wording described and the current UI no longer does).
2. **Fixed preview size set by the caller.** `WishlistView` passes a 100 × 100 px size with `object-cover` and rounded corners, so images of any aspect ratio fill a consistent square without distortion. Size stays a caller concern so the carousel can reuse the component at its own size. *Alternative:* fixed size inside the component (simpler, but would not suit the carousel).
3. **Alt text from the item title.** The caller passes the item title as `alt`, falling back to “Item preview” when the title is empty, so screen readers announce the item rather than a file name. *Alternative:* empty `alt` treating the preview as decorative; rejected because the image is often the main way to recognize a product.
4. **Log failures to the console only.** A failed load is written to the browser console with its URL for debugging; no user-facing error or telemetry is added. *Alternative:* surfacing a toast per broken image, rejected as noisy for a common, harmless condition.

## Risks / Trade-offs

- **Placeholder size could differ from the image size.** The placeholder originally filled its parent instead of receiving the caller's style, so in `WishlistView` a row could shift when an image failed. → Resolved by task 2.1: the placeholder now takes the caller's `className` and `style`, so it keeps the 100 × 100 px preview size, while the carousel's placeholder still fills its own container.
- **The placeholder has no accessible name.** Only a rendered image gets `alt`; the “No Image” text is visible but not tied to the item title. → Acceptable under the current spec; revisit with the accessibility requirement if needed.
- **External images can be slow or blocked.** Item images are loaded directly from third-party hosts, so a host that is down or blocks hotlinking produces the placeholder. → This is the intended degradation; storing image copies is out of scope.
- **Test coverage was thinner than the historical task list implies.** No unit test exercised `ImageWithFallback` directly, and no screenshot-based visual regression tests exist, although historical task 1.5 is checked. → Resolved by task 2.2: focused unit tests now cover missing URLs, load errors and logging, retrying a changed URL, alt text, and stable preview sizing; each was shown to fail when its behavior is broken. Screenshot-based visual regression testing remains out of scope.

## Migration Plan

Not applicable: the behavior is already implemented and deployed with the frontend, and this change adds only planning documentation. There is no data, configuration, or deployment change to roll back.

## Diagrams

### Sequence: render an item preview

```mermaid
sequenceDiagram
  actor V as Viewer
  participant W as WishlistView
  participant I as ImageWithFallback
  participant O as "Image host"
  V->>W: Open a wishlist
  W->>I: Pass image_url, alt text and 100 px size
  alt image_url present
    I->>O: Browser requests the image
    O-->>I: Image or load error
    I-->>V: Show image, or No Image after an error
  else image_url missing
    I-->>V: Show No Image placeholder
  end
```

### State: preview and fallback

```mermaid
stateDiagram-v2
  [*] --> CheckSource
  CheckSource --> Placeholder: No image URL
  CheckSource --> Image: Image URL present
  Image --> Placeholder: Load error
  Placeholder --> CheckSource: Image URL changes
  Image --> CheckSource: Image URL changes
```

**Architecture diagram omitted:** no components or services are added, moved, or removed.

**ER diagram omitted:** no table, query, or authorization change; only the existing `items.image_url` value is read.

**Class diagram omitted:** no new or changed types; `ImageWithFallback` keeps standard image props.
