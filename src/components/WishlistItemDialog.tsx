import { useState, useEffect } from "react";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from "./ui/dialog";
import { Button } from "./ui/button";
import { Input } from "./ui/input";
import { Label } from "./ui/label";
import { Textarea } from "./ui/textarea";
import { ImageSelectionCarousel } from "./ImageSelectionCarousel";
import { fetchOgImage } from "../utils/fetchOgImage";
import { ITEM_IMAGE_TYPES, checkItemImageFile } from "../utils/api";

export interface WishlistItemFormData {
    url: string;
    title: string;
    description: string;
    image_url?: string;
    image_urls?: string[];
    // A photo chosen to upload. The parent uploads it after saving the item.
    image_file?: File | null;
    // The owner asked to remove the item's uploaded photo.
    remove_image?: boolean;
    // Whether the item has an uploaded photo (set only when editing).
    image_uploaded?: boolean;
}

interface WishlistItemDialogProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    mode: "add" | "edit";
    initialData?: WishlistItemFormData;
    onSubmit: (data: WishlistItemFormData) => Promise<void>;
}

type ItemFormProps = Pick<
    WishlistItemDialogProps,
    "mode" | "initialData" | "onSubmit"
>;

// The form state lives here, in a component that exists only while the dialog
// is open. It reads initialData once, when it mounts, so the fields are filled
// from the very first render (no empty flash, nothing typed early gets
// overwritten) and a parent re-render can never reset what the user typed.
// Radix unmounts the dialog content when it closes, so every open starts fresh.
function ItemForm({ mode, initialData, onSubmit }: ItemFormProps) {
    const [initial] = useState(initialData);
    const [url, setUrl] = useState(initial?.url || "");
    const [title, setTitle] = useState(initial?.title || "");
    const [description, setDescription] = useState(initial?.description || "");
    const [previewImages, setPreviewImages] = useState<string[]>(
        initial?.image_urls || []
    );
    // An uploaded item's signed URL is not a link to keep: it is never offered
    // back as the item's external image.
    const [selectedImage, setSelectedImage] = useState(
        initial?.image_uploaded ? "" : initial?.image_url || ""
    );
    const [file, setFile] = useState<File | null>(null);
    const [filePreview, setFilePreview] = useState("");
    const [fileError, setFileError] = useState("");
    const [removeRequested, setRemoveRequested] = useState(false);
    const [isFetchingImages, setIsFetchingImages] = useState(false);
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [debouncedUrl, setDebouncedUrl] = useState("");

    // A photo the owner keeps: the item has one and it was not removed or replaced.
    const keepsUpload = initial?.image_uploaded === true && !removeRequested && !file;
    // Something is shown as the photo: a new file, or the kept upload.
    const hasPhoto = file !== null || keepsUpload;
    // A linked image: the one the item has or the carousel selected, and no photo.
    const hasLink = !file && !keepsUpload && selectedImage !== "";

    // Debounce URL for image fetching
    useEffect(() => {
        const timer = setTimeout(() => {
            setDebouncedUrl(url);
        }, 1000);

        return () => clearTimeout(timer);
    }, [url]);

    // Preview the chosen file, and release the object URL when it changes.
    useEffect(() => {
        if (!file) {
            setFilePreview("");
            return;
        }
        const objectUrl = URL.createObjectURL(file);
        setFilePreview(objectUrl);
        return () => URL.revokeObjectURL(objectUrl);
    }, [file]);

    // Fetch images logic
    useEffect(() => {
        const fetchImages = async () => {
            // Only fetch if we are in Add mode OR if the URL changed in Edit mode
            // Logic: If initialData is present (Edit), only fetch if expected logic dictates.
            // Current behavior in WishlistView:
            // "if (debouncedItemUrl && !editingItem)" -> Only fetched for Add Item
            // BUT, if user changes URL in Edit, we probably want to fetch?
            // The original code PREVENTED fetching in edit mode: "&& !editingItem".
            // Let's stick to the requested parity: "Unify...".
            // If I change URL in Edit, I expect new images.
            // Let's allow fetching if URL is different from initial or if it's add mode.

            // An item with an uploaded photo has no link images to choose from.
            if (initial?.image_uploaded) return;

            const isAddMode = mode === "add";
            const hasUrlChanged = initial ? url !== initial.url : true;

            if (debouncedUrl && (isAddMode || hasUrlChanged)) {
                // Avoid re-fetching if we already have images for this URL (optimization), 
                // but for now let's just trigger it if URL matches debounced and isn't empty.

                // Don't fetch if it's the same as what we just initialized with
                if (initial && debouncedUrl === initial.url && previewImages.length > 0) {
                    return;
                }

                setIsFetchingImages(true);
                try {
                    const images = await fetchOgImage(debouncedUrl);
                    if (images && images.length > 0) {
                        setPreviewImages(images);
                        // Only auto-select if we don't have one or if we just fetched new ones
                        if (!selectedImage || isAddMode) {
                            setSelectedImage(images[0]);
                        }
                    } else {
                        // Only clear if we really failed to find anything for a NEW url
                        if (isAddMode) {
                            setPreviewImages([]);
                            setSelectedImage("");
                        }
                    }
                } catch (error) {
                    console.error("Error fetching images:", error);
                    if (isAddMode) {
                        setPreviewImages([]);
                        setSelectedImage("");
                    }
                } finally {
                    setIsFetchingImages(false);
                }
            }
        };

        fetchImages();
    }, [debouncedUrl, mode, initial]); // removed previewImages rely

    const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
        const chosen = e.target.files?.[0];
        if (!chosen) return;
        const problem = checkItemImageFile(chosen);
        if (problem) {
            setFileError(problem);
            return;
        }
        setFileError("");
        setRemoveRequested(false);
        setSelectedImage("");
        setFile(chosen);
    };

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setIsSubmitting(true);
        try {
            await onSubmit({
                url,
                title,
                description,
                image_url: selectedImage,
                image_urls: previewImages,
                image_file: file,
                remove_image: removeRequested && !file,
                image_uploaded: initial?.image_uploaded,
            });
            // Don't close here, parent handles it or we close on success? 
            // Parent usually closes.
        } finally {
            setIsSubmitting(false);
        }
    };

    const submitText = mode === "add" ? "Add Item" : "Save Changes";
    const submittingText = mode === "add" ? "Adding..." : "Saving...";

    return (
        <form onSubmit={handleSubmit}>
            <div className="grid gap-4 py-4">
                <div className="grid grid-cols-4 items-center gap-4">
                    <Label htmlFor="item-url" className="text-right">
                        URL
                    </Label>
                    <Input
                        id="item-url"
                        value={url}
                        onChange={(e) => setUrl(e.target.value)}
                        className="col-span-3"
                        placeholder="https://example.com/product"
                    />
                </div>

                {/* Carousel */}
                {!hasPhoto && (
                    <div className="grid grid-cols-4 items-start gap-4">
                        <Label className="text-right pt-2">
                            Image {previewImages.length > 0 && `(${previewImages.length})`}
                        </Label>
                        <div className="col-span-3">
                            {isFetchingImages ? (
                                <div className="text-sm text-muted-foreground py-2">
                                    Loading images...
                                </div>
                            ) : previewImages.length > 0 ? (
                                <ImageSelectionCarousel
                                    images={previewImages}
                                    selectedImage={selectedImage}
                                    onSelect={(image) => {
                                        setFile(null);
                                        setFileError("");
                                        setSelectedImage(image);
                                    }}
                                />
                            ) : url ? (
                                <div className="text-sm text-muted-foreground py-2">
                                    {mode === 'add' ? "No images found" : "No images available"}
                                </div>
                            ) : null}
                        </div>
                    </div>
                )}

                {/* Photo: a file the owner uploads instead of a linked image. */}
                <div className="grid grid-cols-4 items-start gap-4">
                    <Label htmlFor="item-photo" className="text-right pt-2">
                        Photo
                    </Label>
                    <div className="col-span-3 space-y-2">
                        {hasLink ? (
                            <div className="flex items-center gap-2 text-sm text-muted-foreground">
                                <span>A linked image is used. Clear it to upload a photo instead.</span>
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    onClick={() => setSelectedImage("")}
                                >
                                    Upload a photo instead
                                </Button>
                            </div>
                        ) : (
                            <>
                                {hasPhoto && (
                                    <img
                                        src={file ? filePreview : initial?.image_url}
                                        alt="Photo preview"
                                        className="h-24 w-24 object-cover rounded-md"
                                    />
                                )}
                                {removeRequested && !file && (
                                    <p className="text-sm text-muted-foreground">
                                        The photo will be removed when you save.
                                    </p>
                                )}
                                <div className="flex flex-wrap items-center gap-2">
                                    <Input
                                        id="item-photo"
                                        type="file"
                                        aria-label="Photo file"
                                        accept={ITEM_IMAGE_TYPES.join(",")}
                                        onChange={handleFileChange}
                                        className="max-w-xs"
                                    />
                                    {file && (
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() => setFile(null)}
                                        >
                                            Clear photo
                                        </Button>
                                    )}
                                    {keepsUpload && (
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() => setRemoveRequested(true)}
                                        >
                                            Remove photo
                                        </Button>
                                    )}
                                    {removeRequested && !file && (
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            onClick={() => setRemoveRequested(false)}
                                        >
                                            Keep photo
                                        </Button>
                                    )}
                                </div>
                                {fileError && (
                                    <p role="alert" className="text-sm text-red-600">
                                        {fileError}
                                    </p>
                                )}
                            </>
                        )}
                    </div>
                </div>

                <div className="grid grid-cols-4 items-center gap-4">
                    <Label htmlFor="item-title" className="text-right">
                        Title
                    </Label>
                    <Input
                        id="item-title"
                        value={title}
                        onChange={(e) => setTitle(e.target.value)}
                        className="col-span-3"
                        placeholder="A cool product"
                    />
                </div>
                <div className="grid grid-cols-4 items-center gap-4">
                    <Label htmlFor="item-description" className="text-right">
                        Description
                    </Label>
                    <Textarea
                        id="item-description"
                        value={description}
                        onChange={(e) => setDescription(e.target.value)}
                        className="col-span-3"
                        placeholder="Any specific details, like size or color"
                    />
                </div>
            </div>
            <div className="flex justify-end">
                <Button type="submit" disabled={isSubmitting}>
                    {isSubmitting ? submittingText : submitText}
                </Button>
            </div>
        </form>
    );
}

export function WishlistItemDialog({
    open,
    onOpenChange,
    mode,
    initialData,
    onSubmit,
}: WishlistItemDialogProps) {
    const titleText = mode === "add" ? "Add a new item" : "Edit Item";
    const descText = mode === "add"
        ? "Enter the details of the item you want to add to your wishlist."
        : "Make changes to your item here. Click save when you're done.";

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-lg overflow-x-hidden">
                <DialogHeader>
                    <DialogTitle>{titleText}</DialogTitle>
                    <DialogDescription>{descText}</DialogDescription>
                </DialogHeader>
                <ItemForm
                    mode={mode}
                    initialData={initialData}
                    onSubmit={onSubmit}
                />
            </DialogContent>
        </Dialog>
    );
}
