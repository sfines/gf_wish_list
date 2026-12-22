import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { vi, describe, it, expect, beforeEach } from "vitest";
import { WishlistView } from "./WishlistView";
import * as api from "../utils/api";
import { toast } from "sonner";

// The API client is mocked; the upload-related helpers keep their real
// behavior, so the messages and the file checks are the ones users see.
vi.mock("../utils/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../utils/api")>();
  return {
    ...actual,
    addItem: vi.fn(),
    updateItem: vi.fn(),
    uploadItemImage: vi.fn(),
    deleteItemImage: vi.fn(),
    fetchOgImage: vi.fn(),
  };
});
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const signed = "https://signed.example/book.png?X-Goog-Signature=abc";

const uploadedItem = {
  id: "i1",
  title: "Book",
  description: "",
  url: "",
  claimed: false,
  addedAt: "2026-01-01T00:00:00Z",
  image_url: signed,
  image_urls: [],
  image_uploaded: true,
};

const wishlist = {
  id: "w1",
  user_id: "u1",
  name: "Birthday",
  description: "",
  share_token: "tok",
  items: [uploadedItem],
  created_at: "2026-01-01T00:00:00Z",
};

function renderView(onUpdate = vi.fn()) {
  render(
    <WishlistView
      wishlist={wishlist}
      isOwner={true}
      accessToken="token"
      onBack={() => {}}
      onUpdate={onUpdate}
      onDelete={() => {}}
    />,
  );
  return onUpdate;
}

describe("WishlistView item photos", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    URL.createObjectURL = vi.fn(() => "blob:preview");
    URL.revokeObjectURL = vi.fn();
  });

  it("saves an uploaded item without sending its signed URL back", async () => {
    vi.mocked(api.updateItem).mockResolvedValue(uploadedItem);
    renderView();

    fireEvent.click(screen.getByRole("button", { name: "Edit item" }));
    fireEvent.change(await screen.findByLabelText("Title"), { target: { value: "Renamed" } });
    fireEvent.click(screen.getByRole("button", { name: "Save Changes" }));

    await waitFor(() => expect(api.updateItem).toHaveBeenCalledTimes(1));
    const [, , , patch] = vi.mocked(api.updateItem).mock.calls[0];
    expect(patch).toEqual({
      title: "Renamed",
      url: "",
      description: "",
      noImageLookup: true,
    });
    expect(patch).not.toHaveProperty("image_url");
  });

  it("removes the photo when asked, then saves", async () => {
    vi.mocked(api.deleteItemImage).mockResolvedValue(undefined);
    vi.mocked(api.updateItem).mockResolvedValue({ ...uploadedItem, image_uploaded: false, image_url: null });
    renderView();

    fireEvent.click(screen.getByRole("button", { name: "Edit item" }));
    fireEvent.click(await screen.findByRole("button", { name: "Remove photo" }));
    fireEvent.click(screen.getByRole("button", { name: "Save Changes" }));

    await waitFor(() => expect(api.deleteItemImage).toHaveBeenCalledWith("token", "w1", "i1"));
    expect(vi.mocked(api.deleteItemImage).mock.invocationCallOrder[0]).toBeLessThan(
      vi.mocked(api.updateItem).mock.invocationCallOrder[0],
    );
  });

  it("creates the item without a link, then uploads the chosen photo", async () => {
    const created = { id: "i2", title: "Lamp", description: "", url: "", image_url: null, image_uploaded: false, created_at: "2026-02-01T00:00:00Z", claimed: false };
    vi.mocked(api.addItem).mockResolvedValue(created);
    vi.mocked(api.uploadItemImage).mockResolvedValue({ ...created, image_uploaded: true, image_url: signed });
    const onUpdate = renderView();

    fireEvent.click(screen.getByText("Add Item"));
    fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Lamp" } });
    const photo = new File([new Uint8Array(1000)], "lamp.jpg", { type: "image/jpeg" });
    fireEvent.change(screen.getByLabelText("Photo file"), { target: { files: [photo] } });
    const addButtons = screen.getAllByText("Add Item");
    fireEvent.click(addButtons[addButtons.length - 1]);

    await waitFor(() => expect(api.uploadItemImage).toHaveBeenCalledWith("token", "w1", "i2", photo));
    const [, , body] = vi.mocked(api.addItem).mock.calls[0];
    expect(body).toMatchObject({ noImageLookup: true });
    expect(body?.image_url).toBeUndefined();
    await waitFor(() => expect(onUpdate).toHaveBeenCalled());
    expect(onUpdate.mock.calls[0][0].items[0]).toMatchObject({ id: "i2", image_uploaded: true });
    expect(toast.success).toHaveBeenCalledWith("Item added to wishlist!");
  });

  it("keeps the new item when its photo upload fails, and says why", async () => {
    const created = { id: "i3", title: "Mug", description: "", url: "", image_url: null, image_uploaded: false, created_at: "2026-02-02T00:00:00Z", claimed: false };
    vi.mocked(api.addItem).mockResolvedValue(created);
    vi.mocked(api.uploadItemImage).mockRejectedValue(
      new api.ApiError("The image could not be used.", { status: 422, detail: "The file could not be decoded as an image." }),
    );
    const onUpdate = renderView();

    fireEvent.click(screen.getByText("Add Item"));
    fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Mug" } });
    const photo = new File([new Uint8Array(1000)], "mug.png", { type: "image/png" });
    fireEvent.change(screen.getByLabelText("Photo file"), { target: { files: [photo] } });
    const addButtons = screen.getAllByText("Add Item");
    fireEvent.click(addButtons[addButtons.length - 1]);

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith("Item added, but its photo was not saved", {
        description: "The file could not be decoded as an image.",
      }),
    );
    expect(onUpdate.mock.calls[0][0].items.map((i: { id: string }) => i.id)).toContain("i3");
  });

  it("uploads a replacement photo on an uploaded item", async () => {
    vi.mocked(api.updateItem).mockResolvedValue(uploadedItem);
    vi.mocked(api.uploadItemImage).mockResolvedValue({ ...uploadedItem, image_url: signed + "&v=2" });
    renderView();

    fireEvent.click(screen.getByRole("button", { name: "Edit item" }));
    const photo = new File([new Uint8Array(500)], "new.webp", { type: "image/webp" });
    fireEvent.change(await screen.findByLabelText("Photo file"), { target: { files: [photo] } });
    fireEvent.click(screen.getByRole("button", { name: "Save Changes" }));

    await waitFor(() => expect(api.uploadItemImage).toHaveBeenCalledWith("token", "w1", "i1", photo));
    expect(vi.mocked(api.updateItem).mock.calls[0][3]).not.toHaveProperty("image_url");
  });
});
