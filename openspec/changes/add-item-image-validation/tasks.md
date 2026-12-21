## 1. Implementation
- [x] 1.1 Verify OG image fetching works when adding items with URLs
- [x] 1.2 Ensure image container displays correctly for items with ogImageUrl
- [x] 1.3 Validate fallback behavior when image fails to load
- [x] 1.4 Confirm items without images display properly without image container
- [x] 1.5 Add visual regression tests for image display scenarios

## 2. Follow-up hardening (gaps found when backfilling design.md)

- [x] 2.1 Keep the “No Image” placeholder the same size as the image preview: apply the caller's sizing (or wrap the placeholder in a sized container) in `src/components/figma/ImageWithFallback.tsx`. Verify with a test or measured layout that a wishlist row does not shift when an image fails to load or has no URL, and that the carousel still renders at its own size.
- [x] 2.2 Add focused unit tests for `ImageWithFallback` covering: no `src` shows the placeholder, a load error swaps the image for the placeholder and logs the failure, a new `src` clears the error and retries the image, and alt text uses the item title with the "Item preview" fallback. Verify `pnpm test` passes and each new test fails when the corresponding behavior is broken.
