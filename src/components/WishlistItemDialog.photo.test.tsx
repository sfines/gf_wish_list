import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { vi, describe, it, expect, beforeEach } from "vitest";
import { WishlistItemDialog } from "./WishlistItemDialog";

vi.mock("../utils/fetchOgImage", () => ({
  fetchOgImage: vi.fn().mockResolvedValue([]),
}));

const MB = 1024 * 1024;

function photoFile(name: string, type: string, size: number) {
  return new File([new Uint8Array(size)], name, { type });
}

const uploadedItem = {
  url: "",
  title: "Socks",
  description: "",
  image_url: "https://signed.example/socks.png?X-Goog-Signature=abc",
  image_urls: [] as string[],
  image_uploaded: true,
};

function renderDialog(
  mode: "add" | "edit",
  initialData: Parameters<typeof WishlistItemDialog>[0]["initialData"],
  onSubmit = vi.fn().mockResolvedValue(undefined),
) {
  render(
    <WishlistItemDialog
      open
      onOpenChange={() => {}}
      mode={mode}
      initialData={initialData}
      onSubmit={onSubmit}
    />,
  );
  return onSubmit;
}

const submit = () => fireEvent.click(screen.getByRole("button", { name: /save changes|add item/i }));

describe("WishlistItemDialog photo", () => {
  beforeEach(() => {
    // jsdom has no object URLs; the preview only needs a string.
    URL.createObjectURL = vi.fn(() => "blob:preview");
    URL.revokeObjectURL = vi.fn();
  });

  it("shows the kept photo and no link carousel for an item with an upload", () => {
    renderDialog("edit", uploadedItem);

    expect(screen.getByAltText("Photo preview")).toHaveAttribute("src", uploadedItem.image_url);
    expect(screen.getByRole("button", { name: "Remove photo" })).toBeInTheDocument();
    expect(screen.queryByText("Image")).not.toBeInTheDocument();
  });

  it("never sends the signed URL back as the item's image on save", async () => {
    const onSubmit = renderDialog("edit", uploadedItem);

    submit();

    await waitFor(() => expect(onSubmit).toHaveBeenCalled());
    const data = onSubmit.mock.calls[0][0];
    expect(data.image_url).toBe("");
    expect(data.image_file).toBeNull();
    expect(data.remove_image).toBe(false);
    expect(data.image_uploaded).toBe(true);
  });

  it("asks to remove the photo on save when Remove is pressed", async () => {
    const onSubmit = renderDialog("edit", uploadedItem);

    fireEvent.click(screen.getByRole("button", { name: "Remove photo" }));
    expect(screen.getByText("The photo will be removed when you save.")).toBeInTheDocument();
    submit();

    await waitFor(() => expect(onSubmit).toHaveBeenCalled());
    expect(onSubmit.mock.calls[0][0].remove_image).toBe(true);
  });

  it("can undo a removal before saving", async () => {
    const onSubmit = renderDialog("edit", uploadedItem);

    fireEvent.click(screen.getByRole("button", { name: "Remove photo" }));
    fireEvent.click(screen.getByRole("button", { name: "Keep photo" }));
    submit();

    await waitFor(() => expect(onSubmit).toHaveBeenCalled());
    expect(onSubmit.mock.calls[0][0].remove_image).toBe(false);
  });

  it("refuses a file over 5 MiB and sends nothing", () => {
    renderDialog("add", { url: "", title: "", description: "" });

    fireEvent.change(screen.getByLabelText("Photo file"), {
      target: { files: [photoFile("big.png", "image/png", 5 * MB + 1)] },
    });

    expect(screen.getByRole("alert")).toHaveTextContent("The image is larger than 5 MiB.");
    expect(screen.queryByAltText("Photo preview")).not.toBeInTheDocument();
  });

  it("refuses an SVG file", () => {
    renderDialog("add", { url: "", title: "", description: "" });

    fireEvent.change(screen.getByLabelText("Photo file"), {
      target: { files: [photoFile("logo.svg", "image/svg+xml", 100)] },
    });

    expect(screen.getByRole("alert")).toHaveTextContent("Choose a JPEG, PNG, WebP or GIF image.");
  });

  it("passes the chosen file to the parent when adding an item", async () => {
    const onSubmit = renderDialog("add", { url: "", title: "Lamp", description: "" });
    const file = photoFile("lamp.jpg", "image/jpeg", 1000);

    fireEvent.change(screen.getByLabelText("Photo file"), { target: { files: [file] } });
    submit();

    await waitFor(() => expect(onSubmit).toHaveBeenCalled());
    const data = onSubmit.mock.calls[0][0];
    expect(data.image_file).toBe(file);
    expect(data.image_url).toBe("");
  });

  it("offers to clear a linked image before a photo can be chosen", () => {
    renderDialog("edit", {
      url: "https://example.com/p",
      title: "Linked",
      description: "",
      image_url: "https://example.com/a.jpg",
      image_urls: [],
    });

    expect(screen.queryByLabelText("Photo file")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Upload a photo instead" }));
    expect(screen.getByLabelText("Photo file")).toBeInTheDocument();
  });
});
