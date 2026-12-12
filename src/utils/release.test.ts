import { afterEach, describe, expect, it, vi } from "vitest";
import { getLatestCommit, sameCommit, shortCommit } from "./release";

const SHA = "490f9d7e979be3cccdb4b6bf9e713be4d06818cb";

describe("sameCommit", () => {
  it("matches identical commits and a commit with its abbreviation", () => {
    expect(sameCommit(SHA, SHA)).toBe(true);
    expect(sameCommit(SHA, SHA.slice(0, 7))).toBe(true);
    expect(sameCommit(SHA.slice(0, 12), SHA)).toBe(true);
    expect(sameCommit(SHA, SHA.toUpperCase())).toBe(true);
  });

  it("does not match different commits", () => {
    expect(sameCommit(SHA, "936b88bbe5ab0f05bf2feef0a897bf1da48461b8")).toBe(false);
  });

  it("never matches on a too-short or empty value", () => {
    expect(sameCommit(SHA, "")).toBe(false);
    expect(sameCommit(SHA, "490f")).toBe(false);
    expect(sameCommit("", "")).toBe(false);
  });
});

it("shortens a commit to seven characters", () => {
  expect(shortCommit(SHA)).toBe("490f9d7");
});

describe("getLatestCommit", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("reads the latest commit on main from GitHub, asking for the bare SHA", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(`${SHA}\n`));
    vi.stubGlobal("fetch", fetchMock);

    await expect(getLatestCommit()).resolves.toBe(SHA);

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("https://api.github.com/repos/sfines/gf_wish_list/commits/main");
    expect(init.headers.Accept).toBe("application/vnd.github.sha");
    // Only a safelisted header, so the browser sends no preflight request.
    expect(Object.keys(init.headers)).toEqual(["Accept"]);
  });

  it("fails when GitHub refuses, for example when rate limited", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("no", { status: 403 })));
    await expect(getLatestCommit()).rejects.toThrow();
  });

  it("fails on a response that is not a commit id", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("<html>oops</html>")));
    await expect(getLatestCommit()).rejects.toThrow();
  });
});
