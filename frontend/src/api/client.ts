// Typed client for the Cave API (SPEC.md section 6).
//
// Every request is same-origin and carries the HttpOnly session cookie. A
// failed request throws an ApiError holding the HTTP status and the server's
// `{"error": "..."}` message. A 401 from anything but the login form also
// calls the handler registered with setUnauthorizedHandler, which sends the
// app back to the login screen.

import type {
  AuthState,
  CreateDemoInput,
  CreateNoteInput,
  CreateVersionInput,
  DemoDetail,
  DemoSummary,
  ListDemosParams,
  TagCount,
  UpdateDemoInput,
  UpdateNoteInput,
  Version,
  VersionNote,
} from "./types";

export type * from "./types";

/** Client-side copy of the server's default MAX_UPLOAD_MB; the server stays the authority. */
export const MAX_AUDIO_UPLOAD_MB = 100;
export const AUDIO_EXTENSIONS = [".mp3", ".wav"] as const;
/** The server's fixed cover limit and allowlist (SPEC.md section 6, upload rules). */
export const MAX_COVER_UPLOAD_MB = 10;
export const COVER_EXTENSIONS = [".jpg", ".jpeg", ".png", ".webp"] as const;

export class ApiError extends Error {
  /** HTTP status, or 0 when the request never got a response. */
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

/** The message to show for any thrown value. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error && err.message) return err.message;
  return "Something went wrong. Try again.";
}

export function isAbort(err: unknown): boolean {
  return err instanceof DOMException && err.name === "AbortError";
}

let unauthorizedHandler: (() => void) | null = null;

/** Registers what happens when the session turns out to be missing or expired. */
export function setUnauthorizedHandler(handler: (() => void) | null): void {
  unauthorizedHandler = handler;
}

const fallbackMessages: Record<number, string> = {
  400: "The server rejected the request.",
  401: "Your session has ended. Log in again.",
  404: "Not found.",
  409: "That conflicts with the current state of the library.",
  413: `That file is too large. Audio can be up to ${MAX_AUDIO_UPLOAD_MB} MB.`,
  415: "That file type isn't supported.",
};

/** The message of an API error body (`{"error": "..."}`), or null if the body is something else. */
function serverMessage(body: string): string | null {
  try {
    const parsed: unknown = JSON.parse(body);
    if (typeof parsed === "object" && parsed !== null && "error" in parsed) {
      const { error } = parsed as { error: unknown };
      if (typeof error === "string" && error !== "") {
        // The API writes messages in lower case; they are shown as sentences.
        return error.charAt(0).toUpperCase() + error.slice(1);
      }
    }
  } catch {
    // Not JSON: a proxy error page, or a connection cut mid-response.
  }
  return null;
}

/** Builds an ApiError from a non-2xx response. */
function errorFromBody(status: number, body: string): ApiError {
  const fallback =
    fallbackMessages[status] ??
    (status >= 500 ? "The server had a problem. Try again in a moment." : `Request failed (HTTP ${status}).`);
  return new ApiError(status, serverMessage(body) ?? fallback);
}

interface RequestOptions {
  method?: string;
  /** Sent as a JSON body. */
  json?: unknown;
  /** Sent as multipart/form-data. */
  form?: FormData;
  signal?: AbortSignal;
  /** Leave the app's auth state alone on a 401 (login form, first session check). */
  keepAuthOn401?: boolean;
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  let body: BodyInit | undefined;
  if (options.json !== undefined) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(options.json);
  } else if (options.form) {
    body = options.form; // the browser sets the multipart boundary
  }

  let res: Response;
  try {
    res = await fetch(path, {
      method: options.method ?? "GET",
      credentials: "same-origin",
      headers,
      body,
      signal: options.signal,
    });
  } catch (err) {
    if (isAbort(err)) throw err;
    throw new ApiError(0, "Can't reach the server. Check your connection and try again.");
  }

  if (!res.ok) {
    const error = errorFromBody(res.status, await res.text().catch(() => ""));
    if (res.status === 401 && !options.keepAuthOn401) unauthorizedHandler?.();
    throw error;
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export interface UploadProgress {
  loaded: number;
  total: number;
  /** 0 to 1. */
  fraction: number;
}

export interface UploadOptions {
  onProgress?: (progress: UploadProgress) => void;
  signal?: AbortSignal;
}

// The server answers an oversized body with 413 and stops reading it. A
// direct connection delivers that 413; a proxy in between (the Vite dev
// proxy does this) may instead report a broken upstream connection, and a
// browser may report a network error. Those cases cannot be told apart from
// a dropped connection, so the message covers both.
const UPLOAD_INTERRUPTED =
  "The upload was cut off before the server accepted it. Check your connection, and that the file is within the server's upload limit.";

/**
 * Multipart upload through XMLHttpRequest, because fetch cannot report upload
 * progress. Resolves and rejects exactly like request().
 */
function upload<T>(method: string, path: string, form: FormData, options: UploadOptions = {}): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const { signal, onProgress } = options;
    const aborted = () => new DOMException("The upload was cancelled.", "AbortError");
    if (signal?.aborted) {
      reject(aborted());
      return;
    }

    const xhr = new XMLHttpRequest();
    xhr.open(method, path);
    xhr.setRequestHeader("Accept", "application/json");

    if (onProgress) {
      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable && event.total > 0) {
          onProgress({ loaded: event.loaded, total: event.total, fraction: event.loaded / event.total });
        }
      };
    }

    const onAbortSignal = () => xhr.abort();
    signal?.addEventListener("abort", onAbortSignal);
    xhr.onloadend = () => signal?.removeEventListener("abort", onAbortSignal);

    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        try {
          resolve((xhr.status === 204 ? undefined : JSON.parse(xhr.responseText)) as T);
        } catch {
          reject(new ApiError(xhr.status, "The server sent a response the app couldn't read."));
        }
        return;
      }
      if (xhr.status === 401) unauthorizedHandler?.();
      // A proxy's own 502-504 page: the proxy lost the server mid-upload.
      const fromProxy = xhr.status >= 502 && xhr.status <= 504 && serverMessage(xhr.responseText) === null;
      reject(fromProxy ? new ApiError(xhr.status, UPLOAD_INTERRUPTED) : errorFromBody(xhr.status, xhr.responseText));
    };
    xhr.onerror = () => reject(new ApiError(0, UPLOAD_INTERRUPTED));
    xhr.onabort = () => reject(aborted());

    xhr.send(form);
  });
}

function setField(form: FormData, name: string, value: string | number | undefined): void {
  if (value !== undefined) form.set(name, String(value));
}

function id(value: string): string {
  return encodeURIComponent(value);
}

/** `<audio src>` for a version; supports HTTP Range. */
export function streamUrl(versionId: string): string {
  return `/api/versions/${id(versionId)}/stream`;
}

/** Download link for a version (`Content-Disposition: attachment`). */
export function downloadUrl(versionId: string): string {
  return `/api/versions/${id(versionId)}/download`;
}

export const api = {
  // ---- Health & auth ----

  health: (signal?: AbortSignal) => request<{ status: string }>("/api/health", { signal }),

  /** 401 `invalid password` is thrown to the caller and does not reset auth state. */
  login: (password: string) =>
    request<AuthState>("/api/auth/login", { method: "POST", json: { password }, keepAuthOn401: true }),

  logout: () => request<AuthState>("/api/auth/logout", { method: "POST" }),

  /**
   * Resolves when a session exists, throws ApiError 401 otherwise. `silent`
   * is for the first check on page load, where "no session" is a normal answer.
   */
  me: (options: { silent?: boolean; signal?: AbortSignal } = {}) =>
    request<AuthState>("/api/auth/me", { keepAuthOn401: options.silent, signal: options.signal }),

  // ---- Demos ----

  listDemos: (params: ListDemosParams = {}, signal?: AbortSignal) => {
    const query = new URLSearchParams();
    if (params.tags?.length) query.set("tag", params.tags.join(","));
    if (params.sort) query.set("sort", params.sort);
    if (params.order) query.set("order", params.order);
    if (params.q) query.set("q", params.q);
    const qs = query.toString();
    return request<DemoSummary[]>(qs ? `/api/demos?${qs}` : "/api/demos", { signal });
  },

  getDemo: (demoId: string, signal?: AbortSignal) => request<DemoDetail>(`/api/demos/${id(demoId)}`, { signal }),

  /** Creates a demo and its v1. Returns 201 with the demo detail. */
  createDemo: (input: CreateDemoInput, options?: UploadOptions) => {
    const form = new FormData();
    form.set("title", input.title);
    setField(form, "version_label", input.version_label);
    setField(form, "bpm", input.bpm);
    setField(form, "musical_key", input.musical_key);
    setField(form, "lyrics", input.lyrics);
    setField(form, "notes", input.notes);
    if (input.tags) form.set("tags", JSON.stringify(input.tags));
    setField(form, "duration_sec", input.duration_sec);
    if (input.peaks) form.set("peaks_json", JSON.stringify(input.peaks));
    // Text fields go first so the server has them before the large file part.
    if (input.cover) form.set("cover", input.cover);
    form.set("audio", input.audio);
    return upload<DemoDetail>("POST", "/api/demos", form, options);
  },

  updateDemo: (demoId: string, changes: UpdateDemoInput) =>
    request<DemoDetail>(`/api/demos/${id(demoId)}`, { method: "PATCH", json: changes }),

  deleteDemo: (demoId: string) => request<void>(`/api/demos/${id(demoId)}`, { method: "DELETE" }),

  /** Replaces the cover (image up to 10 MB). */
  putCover: (demoId: string, cover: File) => {
    const form = new FormData();
    form.set("cover", cover);
    return request<DemoDetail>(`/api/demos/${id(demoId)}/cover`, { method: "PUT", form });
  },

  deleteCover: (demoId: string) => request<void>(`/api/demos/${id(demoId)}/cover`, { method: "DELETE" }),

  // ---- Versions ----

  /** Adds the next version. Returns 201 with the version object. */
  createVersion: (demoId: string, input: CreateVersionInput, options?: UploadOptions) => {
    const form = new FormData();
    setField(form, "label", input.label);
    setField(form, "duration_sec", input.duration_sec);
    if (input.peaks) form.set("peaks_json", JSON.stringify(input.peaks));
    form.set("audio", input.audio);
    return upload<Version>("POST", `/api/demos/${id(demoId)}/versions`, form, options);
  },

  updateVersion: (versionId: string, label: string) =>
    request<Version>(`/api/versions/${id(versionId)}`, { method: "PATCH", json: { label } }),

  /** 409 when it is the demo's last remaining version. */
  deleteVersion: (versionId: string) => request<void>(`/api/versions/${id(versionId)}`, { method: "DELETE" }),

  // ---- Timestamped notes ----

  listNotes: (versionId: string, signal?: AbortSignal) =>
    request<VersionNote[]>(`/api/versions/${id(versionId)}/notes`, { signal }),

  createNote: (versionId: string, input: CreateNoteInput) =>
    request<VersionNote>(`/api/versions/${id(versionId)}/notes`, { method: "POST", json: input }),

  updateNote: (noteId: string, changes: UpdateNoteInput) =>
    request<VersionNote>(`/api/notes/${id(noteId)}`, { method: "PATCH", json: changes }),

  deleteNote: (noteId: string) => request<void>(`/api/notes/${id(noteId)}`, { method: "DELETE" }),

  // ---- Tags ----

  listTags: (signal?: AbortSignal) => request<TagCount[]>("/api/tags", { signal }),
};
