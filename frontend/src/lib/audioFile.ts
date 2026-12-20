import { AUDIO_EXTENSIONS, MAX_AUDIO_UPLOAD_MB } from "../api/client";
import { formatBytes } from "./format";

/** Why this file can't be uploaded as audio, or null when it can. */
export function audioFileProblem(file: File): string | null {
  const name = file.name.toLowerCase();
  if (!AUDIO_EXTENSIONS.some((ext) => name.endsWith(ext))) {
    return "Choose an .mp3 or .wav file.";
  }
  if (file.size > MAX_AUDIO_UPLOAD_MB * 1024 * 1024) {
    return `This file is ${formatBytes(file.size)}. The limit is ${MAX_AUDIO_UPLOAD_MB} MB.`;
  }
  if (file.size === 0) return "This file is empty.";
  return null;
}
