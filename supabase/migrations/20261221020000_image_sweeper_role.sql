-- Dedicated role for the image sweeper job. It can run one function that returns
-- the image paths still referenced by items, and nothing else. The role has no
-- login until an operator sets a password out of band (see api/README.md), so no
-- secret is stored in this migration.

do $$
begin
  if not exists (select 1 from pg_roles where rolname = 'image_sweeper') then
    create role image_sweeper nologin;
  end if;
end
$$;

create or replace function public.referenced_image_paths()
returns setof text
language sql
stable
security definer
set search_path = ''
as $$
  select image_path from public.items where image_path is not null;
$$;

revoke all on function public.referenced_image_paths() from public, anon, authenticated;
grant execute on function public.referenced_image_paths() to image_sweeper;
