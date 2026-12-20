import { useId, useState, type FormEvent } from "react";
import { MAX_AUDIO_UPLOAD_MB, api, type DemoDetail } from "../api/client";
import { audioFileProblem } from "../lib/audioFile";
import { useAudioUpload } from "../lib/useAudioUpload";
import { AudioFilePicker } from "./AudioFilePicker";
import { Modal } from "./Modal";
import { UploadProgress } from "./UploadProgress";
import { button, textInput } from "./ui";

interface UploadModalProps {
  onClose(): void;
  /** Called with the new demo once the server has stored it. */
  onUploaded(demo: DemoDetail): void;
}

/** `night_drive-v2 FINAL.wav` → `night drive-v2 FINAL` */
function titleFromFilename(filename: string): string {
  return filename
    .replace(/\.[^.]+$/, "")
    .replace(/_+/g, " ")
    .trim()
    .slice(0, 200);
}

/** Quick upload: a title and one audio file become a new demo's v1. */
export function UploadModal({ onClose, onUploaded }: UploadModalProps) {
  const [title, setTitle] = useState("");
  // Stop suggesting a title from the file name once the user has typed one.
  const [titleEdited, setTitleEdited] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const upload = useAudioUpload();
  const titleId = useId();

  const { busy } = upload;
  const problem = file ? audioFileProblem(file) : null;
  const canSubmit = !busy && title.trim() !== "" && file !== null && problem === null;

  function chooseFile(next: File | null) {
    setFile(next);
    upload.clearError();
    if (next && !titleEdited) setTitle(titleFromFilename(next.name));
  }

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (!canSubmit || !file) return;
    const demo = await upload.run(file, (analysis, options) =>
      api.createDemo(
        { title: title.trim(), audio: file, duration_sec: analysis?.durationSec, peaks: analysis?.peaks },
        options,
      ),
    );
    if (demo) onUploaded(demo);
  }

  return (
    <Modal title="Upload demo" onClose={onClose} busy={busy}>
      <form onSubmit={onSubmit} noValidate>
        <AudioFilePicker
          file={file}
          onChoose={chooseFile}
          problem={problem}
          hint={`MP3 or WAV, up to ${MAX_AUDIO_UPLOAD_MB} MB. It becomes version 1.`}
          disabled={busy}
        />

        <label htmlFor={titleId} className="mb-1.5 mt-5 block text-sm font-medium text-muted">
          Title
        </label>
        <input
          id={titleId}
          type="text"
          value={title}
          maxLength={200}
          required
          disabled={busy}
          autoComplete="off"
          placeholder="e.g. Night Drive"
          onChange={(event) => {
            setTitle(event.currentTarget.value);
            setTitleEdited(true);
          }}
          className={textInput}
        />

        <UploadProgress phase={upload.phase} />

        {upload.error && (
          <p role="alert" className="mt-5 rounded-md border border-danger/40 bg-danger/10 px-3.5 py-2.5 text-sm text-danger">
            {upload.error}
          </p>
        )}

        <div className="mt-6 flex flex-col-reverse gap-2.5 sm:flex-row sm:justify-end">
          {busy ? (
            <button type="button" onClick={upload.cancel} className={button.secondary}>
              Cancel upload
            </button>
          ) : (
            <button type="button" onClick={onClose} className={button.secondary}>
              Cancel
            </button>
          )}
          <button type="submit" disabled={!canSubmit} className={button.primary}>
            {busy ? "Uploading…" : "Upload demo"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
