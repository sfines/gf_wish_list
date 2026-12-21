-- Checks the items.image_path constraints from 20261221010000_add_item_image_path.sql.
-- Run against a local database: docker exec -i supabase_db_gf_wish_list psql -U postgres -d postgres -v ON_ERROR_STOP=1 -f - < supabase/tests/image_path_constraints.sql
-- Everything runs in one transaction that is rolled back, so no data is left behind.
begin;

insert into auth.users(id, email, aud, role)
  values ('11111111-1111-1111-1111-111111111111', 'constraints@x.io', 'authenticated', 'authenticated');
insert into public.wishlists(id, user_id, name)
  values ('22222222-2222-2222-2222-222222222222', '11111111-1111-1111-1111-111111111111', 'w');
insert into public.items(id, wishlist_id, title, image_url)
  values ('33333333-3333-3333-3333-333333333333', '22222222-2222-2222-2222-222222222222', 'linked', 'https://e.com/a.jpg');
insert into public.items(id, wishlist_id, title)
  values ('44444444-4444-4444-4444-444444444444', '22222222-2222-2222-2222-222222222222', 'uploaded');

do $$
declare
  failed boolean;
begin
  -- Both an upload and an external link: rejected.
  failed := false;
  begin
    update public.items set image_path = 'items/44444444-4444-4444-4444-444444444444/a.jpg', image_url = 'https://e.com/x.jpg'
      where id = '44444444-4444-4444-4444-444444444444';
  exception when check_violation then failed := true; end;
  if not failed then raise exception 'FAIL: path and image_url together were accepted'; end if;

  -- Another item's path: rejected.
  failed := false;
  begin
    update public.items set image_path = 'items/33333333-3333-3333-3333-333333333333/a.jpg'
      where id = '44444444-4444-4444-4444-444444444444';
  exception when check_violation then failed := true; end;
  if not failed then raise exception 'FAIL: another item''s path was accepted'; end if;

  -- Prefix trick (item id followed by a letter, not a slash): rejected.
  failed := false;
  begin
    update public.items set image_path = 'items/44444444-4444-4444-4444-444444444444x/a.jpg'
      where id = '44444444-4444-4444-4444-444444444444';
  exception when check_violation then failed := true; end;
  if not failed then raise exception 'FAIL: prefix-trick path was accepted'; end if;

  -- Own path: accepted.
  update public.items set image_path = 'items/44444444-4444-4444-4444-444444444444/a.jpg'
    where id = '44444444-4444-4444-4444-444444444444';

  -- Null: accepted.
  update public.items set image_path = null where id = '44444444-4444-4444-4444-444444444444';

  raise notice 'image_path constraints: all checks passed';
end
$$;

rollback;
