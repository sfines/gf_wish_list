alter table public.items add column if not exists image_path text;

alter table public.items
  add constraint items_image_path_excludes_image_url
  check (image_path is null or image_url is null);

alter table public.items
  add constraint items_image_path_scoped_to_item
  check (image_path is null or image_path like 'items/' || id::text || '/%');
