/**
 * Returns `value` only if it is an absolute http(s) URL with a host, otherwise
 * undefined. Item links are shown to everyone who opens a shared wishlist, and a
 * `javascript:` or `data:` link would run in that visitor's session when
 * clicked. The API refuses to store such URLs, but rows can also be written
 * straight to Supabase, so the page checks again before rendering a link.
 */
export function safeWebUrl(value: string | null | undefined): string | undefined {
  if (typeof value !== "string" || value === "" || value !== value.trim()) {
    return undefined;
  }
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return undefined;
  }
  if ((url.protocol !== "http:" && url.protocol !== "https:") || url.hostname === "") {
    return undefined;
  }
  return value;
}
