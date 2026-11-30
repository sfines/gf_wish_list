/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** Base URL of the wishlist API, e.g. https://api.example.com. */
  readonly VITE_API_URL?: string;
  /** Overrides the Supabase URL (default: local stack on localhost, production elsewhere). */
  readonly VITE_SUPABASE_URL?: string;
  /** Overrides the Supabase anon key that goes with VITE_SUPABASE_URL. */
  readonly VITE_SUPABASE_ANON_KEY?: string;
}
