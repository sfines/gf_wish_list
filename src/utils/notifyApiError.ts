import { toast } from "sonner";
import { ApiError } from "./api";

/**
 * Reports a failed API action to the user: the problem detail (the ApiError
 * message, i.e. `detail` falling back to `title`) plus "Try again in N
 * seconds" when a retry interval is known. Non-API errors show the
 * `fallback` message the call site already used.
 */
export function notifyApiError(error: unknown, fallback: string): void {
  if (error instanceof ApiError) {
    if (
      typeof error.retryAfterSeconds === "number" &&
      error.retryAfterSeconds > 0
    ) {
      toast.error(error.message, {
        description: `Try again in ${error.retryAfterSeconds} seconds`,
      });
    } else {
      toast.error(error.message);
    }
    return;
  }
  toast.error(fallback);
}
