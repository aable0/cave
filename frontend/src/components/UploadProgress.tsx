import type { UploadPhase } from "../lib/useAudioUpload";

/** The status line and bar shown while an audio upload is running. */
export function UploadProgress({ phase }: { phase: UploadPhase }) {
  if (phase.kind === "idle") return null;

  const analyzing = phase.kind === "analyzing";
  const percent = phase.kind === "uploading" ? Math.round(phase.fraction * 100) : analyzing ? 0 : 100;
  const label = analyzing ? "Analyzing audio…" : phase.kind === "saving" ? "Saving to the library…" : "Uploading…";

  return (
    <div className="mt-5" role="status" aria-live="polite">
      <div className="mb-1.5 flex justify-between text-sm">
        <span>{label}</span>
        {!analyzing && <span className="tabular-nums text-muted">{percent}%</span>}
      </div>
      <div className="h-1 overflow-hidden rounded-full bg-line">
        {analyzing ? (
          // No measurable progress while decoding: a quiet pulse instead of a bar.
          <div className="h-full w-full animate-pulse rounded-full bg-muted/60" />
        ) : (
          <div
            className="h-full rounded-full bg-lamp transition-[width] duration-200"
            style={{ width: `${percent}%` }}
          />
        )}
      </div>
    </div>
  );
}
