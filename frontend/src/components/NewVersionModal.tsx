import { useId, useState, type FormEvent } from "react";
import { MAX_AUDIO_UPLOAD_MB, api, type Version } from "../api/client";
import { audioFileProblem } from "../lib/audioFile";
import { useAudioUpload } from "../lib/useAudioUpload";
import { AudioFilePicker } from "./AudioFilePicker";
import { Modal } from "./Modal";
import { UploadProgress } from "./UploadProgress";
import { button, textInput } from "./ui";

/** The server's limit for a version label. */
export const MAX_VERSION_LABEL = 500;

interface NewVersionModalProps {
  demoId: string;
  demoTitle: string;
  /** The number the upload will get, for the dialog's wording. */
  nextNumber: number;
  onClose(): void;
  /** Called with the stored version. */
  onUploaded(version: Version): void;
}

/** Uploads the next bounce of a demo, with an optional note on what changed. */
export function NewVersionModal({ demoId, demoTitle, nextNumber, onClose, onUploaded }: NewVersionModalProps) {
  const [file, setFile] = useState<File | null>(null);
  const [label, setLabel] = useState("");
  const upload = useAudioUpload();
  const labelId = useId();

  const { busy } = upload;
  const problem = file ? audioFileProblem(file) : null;
  const canSubmit = !busy && file !== null && problem === null;

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (!canSubmit || !file) return;
    const version = await upload.run(file, (analysis, options) =>
      api.createVersion(
        demoId,
        {
          audio: file,
          label: label.trim() || undefined,
          duration_sec: analysis?.durationSec,
          peaks: analysis?.peaks,
        },
        options,
      ),
    );
    if (version) onUploaded(version);
  }

  return (
    <Modal title="New version" onClose={onClose} busy={busy}>
      <form onSubmit={onSubmit} noValidate>
        <AudioFilePicker
          file={file}
          onChoose={(next) => {
            setFile(next);
            upload.clearError();
          }}
          problem={problem}
          hint={`MP3 or WAV, up to ${MAX_AUDIO_UPLOAD_MB} MB. It becomes version ${nextNumber} of ${demoTitle}.`}
          disabled={busy}
        />

        <label htmlFor={labelId} className="mb-1.5 mt-5 block text-sm font-medium text-muted">
          What changed <span className="font-normal text-faint">(optional)</span>
        </label>
        <input
          id={labelId}
          type="text"
          value={label}
          maxLength={MAX_VERSION_LABEL}
          disabled={busy}
          autoComplete="off"
          placeholder="e.g. louder snare, cut intro"
          onChange={(event) => setLabel(event.currentTarget.value)}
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
            {busy ? "Uploading…" : "Upload version"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
