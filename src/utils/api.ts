import { fetchOgImage } from "./fetchOgImage";
import { publicAnonKey as prodAnonKey } from "./supabase/info";

const isLocal =
  typeof window !== "undefined" &&
  (window.location.hostname === "localhost" ||
    window.location.hostname === "127.0.0.1");

const publicAnonKey = isLocal
  ? "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJpc3MiOiJzdXBhYmFzZS1kZW1vIiwicm9sZSI6ImFub24iLCJleHAiOjE5ODM4MTI5OTZ9.CRXP1A7WOeoJeXxjNni43kdQwgnWNReilDMblYTn_I0"
  : prodAnonKey;

// The API base URL is baked in at build time via VITE_API_URL. Only a
// localhost/127.0.0.1 page gets a default; anywhere else the URL must be
// configured, otherwise requests fail with a clear configuration error.
const API_BASE_URL: string | undefined = import.meta.env.VITE_API_URL
  ? import.meta.env.VITE_API_URL
  : isLocal
  ? "http://127.0.0.1:8080"
  : undefined;

/**
 * Error raised for any non-2xx API response. `message` is the problem's
 * `detail`, falling back to `title` (RFC 9457) or a generic sentence derived
 * from the status for non-JSON bodies (e.g. an HTML 502 from a proxy).
 */
export class ApiError extends Error {
  readonly status: number;
  readonly title?: string;
  readonly detail?: string;
  readonly type?: string;
  readonly instance?: string;
  readonly retryAfterSeconds?: number;

  constructor(
    message: string,
    fields: {
      status: number;
      title?: string;
      detail?: string;
      type?: string;
      instance?: string;
      retryAfterSeconds?: number;
    }
  ) {
    super(message);
    this.name = "ApiError";
    this.status = fields.status;
    this.title = fields.title;
    this.detail = fields.detail;
    this.type = fields.type;
    this.instance = fields.instance;
    this.retryAfterSeconds = fields.retryAfterSeconds;
  }
}

// GET, PUT and DELETE are idempotent and may be retried automatically;
// POST and PATCH never are, because a resend could duplicate or overwrite.
const IDEMPOTENT_METHODS = ["GET", "PUT", "DELETE"];
const MAX_AUTO_RETRIES = 2;
const MAX_AUTO_RETRY_WAIT_SECONDS = 30;

// Module-level cooldown: after a 429/503 with a retry interval, no API
// request is sent before this timestamp (epoch ms; 0 means no cooldown).
let cooldownNotBefore = 0;
let cooldownStatus = 503;

/** Test-only hook: clears the module-level cooldown between tests. */
export function __resetCooldownForTests(): void {
  cooldownNotBefore = 0;
  cooldownStatus = 503;
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function readBodyText(response: Response): Promise<string | null> {
  try {
    return await response.text();
  } catch {
    return null;
  }
}

function stringMember(
  body: Record<string, unknown>,
  key: string
): string | undefined {
  const value = body[key];
  return typeof value === "string" ? value : undefined;
}

function positiveSeconds(value: unknown): number | undefined {
  const number =
    typeof value === "number"
      ? value
      : typeof value === "string" && value.trim() !== ""
      ? Number(value)
      : undefined;
  return typeof number === "number" && Number.isFinite(number) && number > 0
    ? Math.ceil(number)
    : undefined;
}

/**
 * The retry interval, in seconds: the `retry_after` problem member first,
 * else the `Retry-After` header as delay-seconds or an HTTP-date.
 */
function retryAfterSeconds(
  body: Record<string, unknown> | null,
  response: Response
): number | undefined {
  const fromBody = positiveSeconds(body ? body["retry_after"] : undefined);
  if (fromBody !== undefined) {
    return fromBody;
  }
  const header = response.headers.get("Retry-After");
  if (typeof header !== "string" || header.trim() === "") {
    return undefined;
  }
  const trimmed = header.trim();
  if (/^\d+$/.test(trimmed)) {
    return positiveSeconds(Number.parseInt(trimmed, 10));
  }
  const dateMs = Date.parse(trimmed);
  if (!Number.isNaN(dateMs)) {
    return positiveSeconds(Math.ceil((dateMs - Date.now()) / 1000));
  }
  return undefined;
}

/** Parses any non-2xx response into an ApiError (problem details first). */
async function buildApiError(response: Response): Promise<ApiError> {
  const status = response.status;
  const bodyText = await readBodyText(response);

  let body: Record<string, unknown> | null = null;
  if (bodyText !== null && bodyText.trim() !== "") {
    try {
      const parsed: unknown = JSON.parse(bodyText);
      if (typeof parsed === "object" && parsed !== null) {
        body = parsed as Record<string, unknown>;
      }
    } catch {
      body = null;
    }
  }

  const title = body ? stringMember(body, "title") : undefined;
  const detail = body ? stringMember(body, "detail") : undefined;
  const type = body ? stringMember(body, "type") : undefined;
  const instance = body ? stringMember(body, "instance") : undefined;

  const message =
    detail || title || `Request failed with status ${status}`;

  return new ApiError(message, {
    status,
    title,
    detail,
    type,
    instance,
    retryAfterSeconds: retryAfterSeconds(body, response),
  });
}

interface RequestOptions {
  method?: string;
  headers?: Record<string, string>;
  body?: BodyInit;
}

/**
 * Shared request helper for every API function: resolves the base URL,
 * honors the global cooldown, turns non-2xx responses into ApiError and
 * returns the parsed JSON body (204 with no body resolves to undefined).
 */
async function request(path: string, options: RequestOptions = {}): Promise<any> {
  const method = options.method ?? "GET";

  if (!API_BASE_URL) {
    throw new Error(
      "VITE_API_URL is not configured: build the front-end with VITE_API_URL set to the API base URL (locally it defaults to http://127.0.0.1:8080)."
    );
  }

  let attempt = 0;
  for (;;) {
    // Honor the cooldown: no request is sent before it passes. Idempotent
    // requests wait it out (bounded by MAX_AUTO_RETRY_WAIT_SECONDS);
    // mutations fail fast with the remaining seconds.
    const remainingMs = cooldownNotBefore - Date.now();
    if (remainingMs > 0) {
      const remainingSeconds = Math.ceil(remainingMs / 1000);
      const waitItOut =
        IDEMPOTENT_METHODS.includes(method) &&
        remainingSeconds <= MAX_AUTO_RETRY_WAIT_SECONDS;
      if (!waitItOut) {
        throw new ApiError("The service is temporarily unavailable.", {
          status: cooldownStatus,
          detail: "The service is temporarily unavailable.",
          retryAfterSeconds: remainingSeconds,
        });
      }
      await sleep(remainingMs);
    }

    const response = await fetch(`${API_BASE_URL}${path}`, {
      method,
      headers: options.headers,
      body: options.body,
    });

    if (!response.ok) {
      const error = await buildApiError(response);
      if (
        (error.status === 429 || error.status === 503) &&
        error.retryAfterSeconds !== undefined
      ) {
        // Remember the "not before" timestamp; nothing is sent before it.
        cooldownNotBefore = Math.max(
          cooldownNotBefore,
          Date.now() + error.retryAfterSeconds * 1000
        );
        cooldownStatus = error.status;

        const shouldRetry =
          IDEMPOTENT_METHODS.includes(method) &&
          error.retryAfterSeconds <= MAX_AUTO_RETRY_WAIT_SECONDS &&
          attempt < MAX_AUTO_RETRIES;
        if (shouldRetry) {
          attempt += 1;
          const waitMs = cooldownNotBefore - Date.now();
          if (waitMs > 0) {
            await sleep(waitMs);
          }
          continue;
        }
      }
      throw error;
    }

    // 2xx: return the parsed JSON body; 204 with no body resolves undefined.
    const bodyText = await readBodyText(response);
    if (bodyText === null || bodyText.trim() === "") {
      return undefined;
    }
    try {
      return JSON.parse(bodyText);
    } catch {
      return undefined;
    }
  }
}

export async function signUp(email: string, password: string, name: string) {
  return request("/signup", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${publicAnonKey}`,
    },
    body: JSON.stringify({ email, password, name }),
  });
}

export async function createWishlist(
  accessToken: string,
  name: string,
  description?: string
) {
  return request("/wishlists", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${accessToken}`,
    },
    body: JSON.stringify({ name, description }),
  });
}

export async function getWishlists(accessToken: string) {
  return request("/wishlists", {
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

export async function getWishlist(accessToken: string, id: string) {
  return request(`/wishlists/${id}`, {
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

// The release the API is running. Public: it needs no account.
export async function getApiVersion(): Promise<{
  version: string;
  commit: string;
}> {
  return request("/version");
}

export async function getSharedWishlist(shareToken: string) {
  return request(`/wishlists/shared/${shareToken}`, {
    headers: {
      Authorization: `Bearer ${publicAnonKey}`,
    },
  });
}

export async function addItem(
  accessToken: string,
  wishlistId: string,
  item: {
    url?: string;
    description?: string;
    title?: string;
    image_url?: string;
    image_urls?: string[];
    // Set when a photo will be uploaded: the item must not get a link image.
    noImageLookup?: boolean;
  }
) {
  const { noImageLookup, ...fields } = item;
  if (noImageLookup) {
    return request(`/wishlists/${wishlistId}/items`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${accessToken}`,
      },
      body: JSON.stringify(fields),
    });
  }

  // Fetch OG image client-side before sending to API
  let image_url = item.image_url || "";
  let image_urls: string[] = item.image_urls || [];

  if (item.url && image_urls.length === 0) {
    try {
      const images = await fetchOgImage(item.url);
      if (images && images.length > 0) {
        image_urls = images;
        // If we didn't have a specific image selected, use the first one
        if (!image_url) {
          image_url = images[0];
        }
      }
    } catch (error) {
      console.warn("[addItem] Failed to fetch OG image:", error);
    }
  }

  const data = await request(`/wishlists/${wishlistId}/items`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${accessToken}`,
    },
    body: JSON.stringify({ ...item, image_url, image_urls }),
  });

  // Polyfill image_urls if backend dropped them but we have them generated client-side
  if (
    data &&
    (!data.image_urls || data.image_urls.length === 0) &&
    image_urls.length > 0
  ) {
    console.warn(
      "[addItem] Backend missing image_urls, polyfilling from request"
    );
    data.image_urls = image_urls;
  }

  return data;
}

export async function deleteItem(
  accessToken: string,
  wishlistId: string,
  itemId: string
) {
  return request(`/wishlists/${wishlistId}/items/${itemId}`, {
    method: "DELETE",
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

export async function updateItem(
  accessToken: string,
  wishlistId: string,
  itemId: string,
  updates: {
    title?: string;
    url?: string;
    description?: string;
    image_url?: string;
    // Set for an item with an uploaded photo: send only the fields given, and
    // never a link image, which the API refuses while a photo exists.
    noImageLookup?: boolean;
  }
) {
  if (updates.noImageLookup) {
    const { noImageLookup, ...fields } = updates;
    return request(`/wishlists/${wishlistId}/items/${itemId}`, {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${accessToken}`,
      },
      body: JSON.stringify(fields),
    });
  }

  // Fetch OG image client-side if URL changed
  let image_url: string | undefined = updates.image_url;
  let image_urls: string[] | undefined;

  if (updates.url) {
    try {
      const images = await fetchOgImage(updates.url);
      if (images && images.length > 0) {
        image_urls = images;
        // Only override if we don't have a specific one (explicit selection wins)
        if (!image_url) {
          image_url = images[0];
        }
      } else {
        if (!image_url) image_url = ""; // clear if NO images found and no explicit one
        image_urls = [];
      }
    } catch (error) {
      console.warn("Failed to fetch OG image:", error);
      if (!image_url) image_url = "";
      image_urls = [];
    }
  }

  return request(`/wishlists/${wishlistId}/items/${itemId}`, {
    method: "PATCH",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${accessToken}`,
    },
    body: JSON.stringify({ ...updates, image_url, image_urls }),
  });
}

// Claiming needs no user token; the public anon key is still sent.
export async function updateItemClaimed(
  wishlistId: string,
  itemId: string,
  claimed: boolean
) {
  return request(`/wishlists/${wishlistId}/items/${itemId}/claim`, {
    method: claimed ? "PUT" : "DELETE",
    headers: {
      Authorization: `Bearer ${publicAnonKey}`,
    },
  });
}

export async function deleteWishlist(accessToken: string, wishlistId: string) {
  return request(`/wishlists/${wishlistId}`, {
    method: "DELETE",
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

export async function updateWishlist(
  accessToken: string,
  wishlistId: string,
  updates: { name?: string; description?: string }
) {
  return request(`/wishlists/${wishlistId}`, {
    method: "PATCH",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${accessToken}`,
    },
    body: JSON.stringify(updates),
  });
}

// Makes sure the wishlist has a share token and returns the wishlist with it.
// Wishlists created before share tokens existed have none; asking again returns
// the same token, so a link that was already handed out keeps working.
export async function shareWishlist(accessToken: string, wishlistId: string) {
  return request(`/wishlists/${wishlistId}/share`, {
    method: "PUT",
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

export async function followWishlist(accessToken: string, wishlistId: string) {
  return request(`/wishlists/${wishlistId}/follow`, {
    method: "PUT",
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

export async function unfollowWishlist(
  accessToken: string,
  wishlistId: string
) {
  return request(`/wishlists/${wishlistId}/follow`, {
    method: "DELETE",
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

export async function getFollowingStatus(
  accessToken: string,
  wishlistId: string
) {
  return request(`/wishlists/${wishlistId}/follow`, {
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

// ---- item photos -----------------------------------------------------------------

// Same limits the API enforces (api/internal/httpapi/item_images.go). The browser
// checks them first so an obvious mistake is caught before anything is sent.
export const ITEM_IMAGE_TYPES = ["image/jpeg", "image/png", "image/webp", "image/gif"];
export const ITEM_IMAGE_MAX_BYTES = 5 * 1024 * 1024;

/** A message for the user if the file cannot be uploaded, else null. */
export function checkItemImageFile(file: File): string | null {
  if (!ITEM_IMAGE_TYPES.includes(file.type)) {
    return "Choose a JPEG, PNG, WebP or GIF image.";
  }
  if (file.size > ITEM_IMAGE_MAX_BYTES) {
    return "The image is larger than 5 MiB.";
  }
  return null;
}

export async function uploadItemImage(
  accessToken: string,
  wishlistId: string,
  itemId: string,
  file: File
) {
  return request(`/wishlists/${wishlistId}/items/${itemId}/image`, {
    method: "PUT",
    headers: {
      "Content-Type": file.type,
      Authorization: `Bearer ${accessToken}`,
    },
    body: file,
  });
}

export async function deleteItemImage(
  accessToken: string,
  wishlistId: string,
  itemId: string
) {
  return request(`/wishlists/${wishlistId}/items/${itemId}/image`, {
    method: "DELETE",
    headers: {
      Authorization: `Bearer ${accessToken}`,
    },
  });
}

/**
 * The message to show for a failed photo upload or removal. The API's own detail
 * is used where it is specific; otherwise the status decides.
 */
export function itemImageErrorMessage(error: unknown): string {
  if (!(error instanceof ApiError)) {
    return "The photo could not be saved.";
  }
  switch (error.status) {
    case 409:
      return "This item already has an image link. Remove the link before uploading a photo.";
    case 413:
      return "The image is larger than 5 MiB.";
    case 415:
      return "Choose a JPEG, PNG, WebP or GIF image.";
    case 422:
      return error.detail || "The image could not be used.";
    case 503:
      return "Photo uploads are unavailable right now. Try again later.";
    default:
      return error.message || "The photo could not be saved.";
  }
}
