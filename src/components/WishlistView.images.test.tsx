import type { ComponentProps } from "react";
import { render, screen, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { WishlistView } from "./WishlistView";

vi.mock("../utils/api");

type Item = ComponentProps<typeof WishlistView>["wishlist"]["items"][number];

const item = (overrides: Partial<Item>): Item => ({
  id: "item",
  title: "Socks",
  description: "",
  url: "",
  image_url: "https://example.com/socks.jpg",
  image_urls: [],
  claimed: false,
  addedAt: "2026-12-01T00:00:00Z",
  ...overrides,
});

const renderWithItems = (items: Item[]) =>
  render(
    <WishlistView
      wishlist={{
        id: "1",
        name: "Test Wishlist",
        description: "",
        share_token: "abc123",
        items,
        created_at: "2026-12-01T00:00:00Z",
      }}
      isOwner={true}
      onBack={() => {}}
      onUpdate={() => {}}
      onDelete={() => {}}
    />,
  );

describe("WishlistView item images", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    vi.spyOn(console, "error").mockImplementation(() => {});
  });

  it("uses the item title as the image's alt text", () => {
    renderWithItems([item({ title: "Wool socks" })]);

    expect(screen.getByAltText("Wool socks")).toHaveAttribute(
      "src",
      "https://example.com/socks.jpg",
    );
  });

  it('falls back to "Item preview" alt text when the item has no title', () => {
    renderWithItems([item({ title: "" })]);

    expect(screen.getByAltText("Item preview")).toBeInTheDocument();
  });

  it("keeps the 100 px preview size when an image fails or is missing", () => {
    renderWithItems([
      item({ id: "a", title: "Broken" }),
      item({ id: "b", title: "Missing", image_url: "", addedAt: "2026-12-02T00:00:00Z" }),
    ]);

    fireEvent.error(screen.getByAltText("Broken"));

    const placeholders = screen.getAllByText("No Image").map((label) => label.closest("div")!);
    expect(placeholders).toHaveLength(2);
    for (const placeholder of placeholders) {
      expect(placeholder.style.width).toBe("100px");
      expect(placeholder.style.height).toBe("100px");
      expect(placeholder.style.minWidth).toBe("100px");
      expect(placeholder.style.minHeight).toBe("100px");
    }
  });
});
