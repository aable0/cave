// Response and request shapes of the Cave API, exactly as SPEC.md section 6
// documents them. Timestamps are RFC 3339 UTC strings.

/** The `latest_version` object of a demo summary. */
export interface VersionSummary {
  id: string;
  demo_id: string;
  version_number: number;
  label: string;
  original_name: string;
  mime_type: string; // "audio/mpeg" | "audio/wav"
  size_bytes: number;
  duration_sec: number | null;
  created_at: string;
}

/** An entry of a demo detail's `versions` list. */
export interface Version extends VersionSummary {
  peaks: number[] | null;
  note_count: number;
}

/** A list item of `GET /api/demos`. */
export interface DemoSummary {
  id: string;
  title: string;
  bpm: number | null;
  musical_key: string | null;
  tags: string[];
  cover_url: string | null;
  created_at: string;
  updated_at: string;
  audio_updated_at: string;
  version_count: number;
  latest_version: VersionSummary | null;
}

/** `GET /api/demos/{id}`: the summary plus text fields and all versions, newest first. */
export interface DemoDetail extends DemoSummary {
  lyrics: string;
  notes: string;
  versions: Version[];
}

export interface VersionNote {
  id: string;
  version_id: string;
  timestamp_sec: number;
  body: string;
  created_at: string;
}

export interface TagCount {
  name: string;
  demo_count: number;
}

export interface AuthState {
  authenticated: boolean;
}

export interface ListDemosParams {
  /** Demos must carry every tag (AND filter). */
  tags?: string[];
  sort?: "audio_updated_at" | "created_at";
  order?: "desc" | "asc";
  /** Case-insensitive search in title and general notes. */
  q?: string;
}

/** Fields of the multipart `POST /api/demos`. Only `title` and `audio` are required. */
export interface CreateDemoInput {
  title: string;
  audio: File;
  version_label?: string;
  bpm?: number;
  musical_key?: string;
  lyrics?: string;
  notes?: string;
  tags?: string[];
  duration_sec?: number;
  peaks?: number[];
  cover?: File;
}

/** Fields of the multipart `POST /api/demos/{id}/versions`. */
export interface CreateVersionInput {
  audio: File;
  label?: string;
  duration_sec?: number;
  peaks?: number[];
}

/** `PATCH /api/demos/{id}`: only the fields present change; `null` clears bpm and key. */
export interface UpdateDemoInput {
  title?: string;
  bpm?: number | null;
  musical_key?: string | null;
  lyrics?: string;
  notes?: string;
  /** Replaces the whole tag set. */
  tags?: string[];
}

export interface CreateNoteInput {
  timestamp_sec: number;
  body: string;
}

export type UpdateNoteInput = Partial<CreateNoteInput>;
