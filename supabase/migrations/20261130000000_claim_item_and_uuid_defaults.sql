-- Reconcile migrations with production and fix item claiming.
-- See openspec/changes/refactor-api-to-go (tasks 1.1, 1.2).

-- 1. Production uses gen_random_uuid(); the earliest migrations used uuid_generate_v4().
ALTER TABLE public.wishlists          ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE public.items              ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE public.wishlist_followers ALTER COLUMN id SET DEFAULT gen_random_uuid();

-- 2. Claiming an item.
-- Visitors holding a share link must be able to mark an item as purchased, but the
-- items UPDATE policy is (correctly) owner-only. This function changes ONLY the
-- `claimed` column, only for an item of the named wishlist, and only if that
-- wishlist is shared, so general item updates stay closed. Taking the wishlist id
-- makes "this item belongs to that wishlist" part of the same statement, so a
-- mismatched pair finds nothing. It replaces the old API's writes to `purchased`
-- and `purchased_by`, which never existed as columns.
CREATE OR REPLACE FUNCTION public.claim_item(p_wishlist_id uuid, p_item_id uuid, p_claimed boolean)
RETURNS SETOF public.items
LANGUAGE sql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
  UPDATE public.items AS i
  SET claimed = p_claimed
  WHERE i.id = p_item_id
    AND i.wishlist_id = p_wishlist_id
    AND EXISTS (
      SELECT 1 FROM public.wishlists w
      WHERE w.id = i.wishlist_id AND w.share_token IS NOT NULL
    )
  RETURNING i.*;
$$;

REVOKE ALL ON FUNCTION public.claim_item(uuid, uuid, boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.claim_item(uuid, uuid, boolean) TO anon, authenticated;
