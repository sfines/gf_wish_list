// Runs on a host that is not localhost, where the client must use production.
// @vitest-environment jsdom
// @vitest-environment-options { "url": "https://wishlist.example.com/" }

import { expect, it, vi } from "vitest";
import { projectId } from "./supabase/info";

const createClient = vi.fn(() => ({}));
vi.mock("@supabase/supabase-js", () => ({ createClient }));

it("uses the production project when served from another host", async () => {
  const { createClient: make } = await import("./supabase-client");
  make();
  expect((createClient.mock.calls[0] as unknown as [string])[0]).toBe(
    `https://${projectId}.supabase.co`
  );
});
