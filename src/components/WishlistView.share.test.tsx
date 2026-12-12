import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { vi, describe, it, expect, beforeEach } from "vitest";
import { WishlistView } from "./WishlistView";
import * as api from "../utils/api";

vi.mock("../utils/api");
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const base = {
  id: "w1",
  user_id: "u1",
  name: "Birthday",
  description: "Things I like",
  items: [],
  created_at: "2026-01-01T00:00:00Z",
};

function renderView(
  wishlist: Record<string, unknown>,
  props: { isOwner?: boolean; accessToken?: string; onUpdate?: () => void } = {}
) {
  return render(
    <WishlistView
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      wishlist={wishlist as any}
      isOwner={props.isOwner ?? true}
      accessToken={props.accessToken ?? "token"}
      onBack={() => {}}
      onUpdate={props.onUpdate}
      onDelete={() => {}}
    />
  );
}

const openShare = () =>
  fireEvent.click(screen.getByRole("button", { name: /^share$/i }));
const linkField = () => screen.getByRole("textbox") as HTMLInputElement;

// Wishlists created before share tokens existed have none, and the link was
// built from it: ".../?share=null", which opens the sign-in page.
describe("sharing a wishlist", () => {
  beforeEach(() => vi.clearAllMocks());

  it("shows the link of a wishlist that already has a token, without asking the API", async () => {
    renderView({ ...base, share_token: "tok-1" });
    openShare();
    expect(linkField().value).toBe(`${window.location.origin}?share=tok-1`);
    expect(vi.mocked(api).shareWishlist).not.toHaveBeenCalled();
  });

  it("asks the API for a token when the owner shares a wishlist that has none", async () => {
    vi.mocked(api).shareWishlist.mockResolvedValue({
      ...base,
      share_token: "fresh",
    });
    const onUpdate = vi.fn();
    renderView({ ...base, share_token: null }, { onUpdate });
    openShare();

    await waitFor(() =>
      expect(linkField().value).toBe(`${window.location.origin}?share=fresh`)
    );
    expect(vi.mocked(api).shareWishlist).toHaveBeenCalledTimes(1);
    expect(vi.mocked(api).shareWishlist).toHaveBeenCalledWith("token", "w1");
    // The page learns the token, so it is not requested again.
    expect(onUpdate).toHaveBeenCalledWith(
      expect.objectContaining({ id: "w1", share_token: "fresh" })
    );
  });

  it("never offers a link containing 'null' while the token is being created", async () => {
    let resolve!: (v: unknown) => void;
    vi.mocked(api).shareWishlist.mockReturnValue(
      new Promise((r) => (resolve = r)) as never
    );
    renderView({ ...base, share_token: null });
    openShare();

    expect(screen.getByText(/preparing/i)).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /copy/i })).toBeDisabled();

    resolve({ ...base, share_token: "fresh" });
    await waitFor(() => expect(linkField().value).toContain("share=fresh"));
  });

  it("says so, with a retry, when the token cannot be created", async () => {
    vi.mocked(api)
      .shareWishlist.mockRejectedValueOnce(new Error("boom"))
      .mockResolvedValueOnce({ ...base, share_token: "second-try" });
    vi.spyOn(console, "error").mockImplementation(() => {});
    renderView({ ...base, share_token: null });
    openShare();

    expect(await screen.findByText(/couldn.t create a share link/i)).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /copy/i })).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: /try again/i }));
    await waitFor(() => expect(linkField().value).toContain("share=second-try"));
  });

  it("does not ask for a token on behalf of someone who is not the owner", async () => {
    vi.mocked(api).getFollowingStatus.mockResolvedValue({ is_following: false });
    renderView({ ...base, share_token: "tok-1" }, { isOwner: false });
    openShare();
    expect(linkField().value).toContain("share=tok-1");
    expect(vi.mocked(api).shareWishlist).not.toHaveBeenCalled();
  });
});
