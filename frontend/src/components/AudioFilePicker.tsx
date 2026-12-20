import { useId, useState, type DragEvent } from "react";
import { formatBytes } from "../lib/format";

interface AudioFilePickerProps {
  file: File | null;
  onChoose(file: File | null): void;
  /** Why the chosen file can't be used; shown in place of the hint. */
  problem: string | null;
  /** Shown under the picker while there is no problem. */
  hint: string;
  disabled?: boolean;
}

/** A labelled drop zone and file button for one .mp3 or .wav file. */
export function AudioFilePicker({ file, onChoose, problem, hint, disabled = false }: AudioFilePickerProps) {
  const [dragOver, setDragOver] = useState(false);
  const inputId = useId();
  const hintId = useId();

  function onDrop(event: DragEvent<HTMLLabelElement>) {
    event.preventDefault();
    setDragOver(false);
    if (disabled) return;
    const dropped = event.dataTransfer.files[0];
    if (dropped) onChoose(dropped);
  }

  return (
    <>
      <label htmlFor={inputId} className="mb-1.5 block text-sm font-medium text-muted">
        Audio file
      </label>
      <label
        htmlFor={inputId}
        onDragOver={(event) => {
          event.preventDefault();
          if (!disabled) setDragOver(true);
        }}
        onDragLeave={() => setDragOver(false)}
        onDrop={onDrop}
        className={`flex min-h-20 items-center gap-3 rounded-md border border-dashed px-4 py-3 transition-colors focus-within:border-lamp ${
          dragOver ? "border-lamp bg-raised" : problem ? "border-danger/60" : "border-line hover:bg-raised"
        } ${disabled ? "pointer-events-none opacity-60" : ""}`}
      >
        {file ? (
          <span className="min-w-0 flex-1">
            <span className="block truncate font-medium">{file.name}</span>
            <span className="block text-sm tabular-nums text-muted">{formatBytes(file.size)}</span>
          </span>
        ) : (
          <span className="min-w-0 flex-1 text-muted">
            <span className="block font-medium text-chalk">Choose a bounce</span>
            {/* Dropping a file only exists with a mouse or trackpad. */}
            <span className="block text-sm [@media(pointer:coarse)]:hidden">or drop it here</span>
          </span>
        )}
        <span className="shrink-0 rounded-md border border-line px-3 py-1.5 text-sm font-semibold">
          {file ? "Change" : "Browse"}
        </span>
        <input
          id={inputId}
          type="file"
          // Both forms: extensions for desktop pickers, MIME types for iOS.
          accept=".mp3,.wav,audio/mpeg,audio/wav,audio/x-wav"
          disabled={disabled}
          data-autofocus
          aria-describedby={hintId}
          aria-invalid={problem !== null}
          onChange={(event) => onChoose(event.currentTarget.files?.[0] ?? null)}
          className="sr-only"
        />
      </label>
      <p id={hintId} className={`mt-1.5 text-sm ${problem ? "text-danger" : "text-faint"}`}>
        {problem ?? hint}
      </p>
    </>
  );
}
