import { describe, expect, it } from "vitest";
import { safeWebUrl } from "./safeUrl";

describe("safeWebUrl", () => {
  it("keeps absolute http and https URLs", () => {
    expect(safeWebUrl("https://example.com/p?id=1#x")).toBe("https://example.com/p?id=1#x");
    expect(safeWebUrl("http://example.com")).toBe("http://example.com");
    expect(safeWebUrl("HTTPS://Example.com")).toBe("HTTPS://Example.com");
  });

  it.each([
    "javascript:alert(1)",
    "JaVaScRiPt:alert(1)",
    " javascript:alert(1)",
    "\tjavascript:alert(1)",
    "java\nscript:alert(1)",
    "data:text/html,<script>alert(1)</script>",
    "vbscript:x",
    "file:///etc/passwd",
    "//example.com/x",
    "/relative",
    "example.com",
    "https://",
    "",
  ])("refuses %j", (value) => {
    expect(safeWebUrl(value)).toBeUndefined();
  });

  it("refuses values that are not strings", () => {
    expect(safeWebUrl(undefined)).toBeUndefined();
    expect(safeWebUrl(null)).toBeUndefined();
    expect(safeWebUrl(42 as unknown as string)).toBeUndefined();
  });
});
