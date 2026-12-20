import { COVER_EXTENSIONS, MAX_COVER_UPLOAD_MB } from "../api/client";
import { formatBytes } from "./format";

/** `accept` for a cover file input: extensions for desktop pickers, MIME types for iOS. */
export const COVER_ACCEPT = ".jpg,.jpeg,.png,.webp,image/jpeg,image/png,image/webp";

/** Why this file can't be uploaded as a cover, or null when it can. */
export function coverFileProblem(file: File): string | null {
  const name = file.name.toLowerCase();
  if (!COVER_EXTENSIONS.some((ext) => name.endsWith(ext))) {
    // iPhone photos are often HEIC, which the server does not store.
    return "Choose a JPEG, PNG or WebP image.";
  }
  if (file.size > MAX_COVER_UPLOAD_MB * 1024 * 1024) {
    return `This image is ${formatBytes(file.size)}. The limit is ${MAX_COVER_UPLOAD_MB} MB.`;
  }
  if (file.size === 0) return "This file is empty.";
  return null;
}
