-- Retire the legacy key-value store used only by the retired Deno Edge
-- Functions (see openspec/changes/complete-go-api-migration). The Go API
-- stores wishlists and items in `public.wishlists` and `public.items`.
-- Forward-only, scoped to this one table; no CASCADE so any overlooked
-- dependency blocks the drop instead of being silently removed.
DROP TABLE IF EXISTS public.kv_store_a8f4bfaf;
