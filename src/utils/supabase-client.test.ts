// @vitest-environment jsdom
// @vitest-environment-options { "url": "http://localhost:5173/" }

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// The client reads its configuration when the module loads, so each test
// imports a fresh copy of it and records what it was created with.
const createClient = vi.fn(() => ({}));
vi.mock("@supabase/supabase-js", () => ({ createClient }));

async function load() {
  vi.resetModules();
  const mod = await import("./supabase-client");
  mod.createClient();
  return createClient.mock.calls[0] as unknown as [string, string];
}

describe("supabase client configuration", () => {
  beforeEach(() => createClient.mockClear());
  afterEach(() => vi.unstubAllEnvs());

  it("defaults to the local Supabase on localhost", async () => {
    const [url] = await load();
    expect(url).toBe("http://127.0.0.1:54321");
  });

  it("lets VITE_SUPABASE_URL point a local build at another stack", async () => {
    vi.stubEnv("VITE_SUPABASE_URL", "http://127.0.0.1:55321");
    const [url] = await load();
    expect(url).toBe("http://127.0.0.1:55321");
  });

  it("lets VITE_SUPABASE_ANON_KEY override the key", async () => {
    vi.stubEnv("VITE_SUPABASE_ANON_KEY", "custom-key");
    const [, key] = await load();
    expect(key).toBe("custom-key");
  });
});
