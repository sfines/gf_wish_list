/// <reference types="vite/client" />

/** The version in package.json, substituted at build time (see vite.config.ts). */
declare const __APP_VERSION__: string;

interface ImportMetaEnv {
  /** Commit this build was made from; set by the deploy build, absent in development. */
  readonly VITE_APP_COMMIT?: string;
  /** Base URL of the wishlist API, e.g. https://api.example.com. */
  readonly VITE_API_URL?: string;
  /** Overrides the Supabase URL (default: local stack on localhost, production elsewhere). */
  readonly VITE_SUPABASE_URL?: string;
  /** Overrides the Supabase anon key that goes with VITE_SUPABASE_URL. */
  readonly VITE_SUPABASE_ANON_KEY?: string;
}
