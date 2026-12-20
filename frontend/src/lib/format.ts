const pad = (n: number) => String(n).padStart(2, "0");

/** Playback time: `3:07`, or `1:02:45` from an hour up. */
export function formatTime(totalSeconds: number): string {
  if (!Number.isFinite(totalSeconds) || totalSeconds < 0) return "0:00";
  const whole = Math.floor(totalSeconds);
  const hours = Math.floor(whole / 3600);
  const minutes = Math.floor((whole % 3600) / 60);
  const seconds = whole % 60;
  return hours > 0 ? `${hours}:${pad(minutes)}:${pad(seconds)}` : `${minutes}:${pad(seconds)}`;
}

const relative = new Intl.RelativeTimeFormat("en", { numeric: "auto" });

const UNITS: ReadonlyArray<[seconds: number, unit: Intl.RelativeTimeFormatUnit]> = [
  [31_557_600, "year"],
  [2_629_800, "month"],
  [604_800, "week"],
  [86_400, "day"],
  [3_600, "hour"],
  [60, "minute"],
];

/** `3 hours ago`, `yesterday`, `last week`. */
export function relativeTime(iso: string, now: number = Date.now()): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return "";
  const diff = (then - now) / 1000;
  const abs = Math.abs(diff);
  if (abs < 45) return "just now";
  for (const [seconds, unit] of UNITS) {
    if (abs >= seconds) return relative.format(Math.round(diff / seconds), unit);
  }
  return relative.format(Math.sign(diff) || -1, "minute");
}

const absolute = new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "short" });

/** `Dec 5, 2026, 9:52 PM` in the viewer's time zone. */
export function formatDateTime(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? "" : absolute.format(date);
}

/** `16 KB`, `48.2 MB`. */
export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  const mb = bytes / (1024 * 1024);
  return `${mb >= 100 ? Math.round(mb) : mb.toFixed(1)} MB`;
}

/** `audio/wav` → `WAV`, `audio/mpeg` → `MP3`. */
export function formatAudioType(mimeType: string): string {
  if (mimeType === "audio/mpeg") return "MP3";
  if (mimeType === "audio/wav") return "WAV";
  return mimeType;
}

/**
 * Reads a time someone typed: `83`, `1:23`, `1:23.5` or `1:02:03`.
 * Returns seconds, or null if it is not a time.
 */
export function parseTimestamp(text: string): number | null {
  const parts = text.trim().split(":");
  if (parts.length < 1 || parts.length > 3) return null;
  let total = 0;
  for (const [index, part] of parts.entries()) {
    const isLast = index === parts.length - 1;
    // Only the seconds may have a fraction; minutes and hours are whole.
    if (!(isLast ? /^\d+(\.\d+)?$/ : /^\d+$/).test(part)) return null;
    const value = Number(part);
    // With a colon in front of them, seconds and minutes stop at 59.
    if (index > 0 && value >= 60) return null;
    total = total * 60 + value;
  }
  return Number.isFinite(total) ? total : null;
}

/** A time as it is typed into a timestamp field: `1:23`, or `1:23.5` when it has a fraction. */
export function formatTimestampInput(seconds: number): string {
  const tenths = Math.round(Math.max(0, seconds) * 10);
  const whole = Math.floor(tenths / 10);
  const fraction = tenths % 10;
  return fraction === 0 ? formatTime(whole) : `${formatTime(whole)}.${fraction}`;
}
