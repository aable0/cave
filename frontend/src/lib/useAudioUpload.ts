import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage, isAbort, type UploadOptions } from "../api/client";
import { analyzeAudio, type AudioAnalysis } from "./waveform";

export type UploadPhase =
  | { kind: "idle" }
  // Decoding the file in the browser to get its duration and waveform.
  | { kind: "analyzing" }
  | { kind: "uploading"; fraction: number }
  // All bytes are sent; the server is checking and storing the file.
  | { kind: "saving" };

/**
 * The steps every audio upload goes through: analyze the file for its
 * waveform, then send it with progress. Analysis never blocks the upload:
 * `send` receives null when the browser could not decode the file.
 */
export function useAudioUpload() {
  const [phase, setPhase] = useState<UploadPhase>({ kind: "idle" });
  const [error, setError] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  // Leaving the dialog by any route cancels a running upload.
  useEffect(() => () => abortRef.current?.abort(), []);

  /** Resolves with what `send` returned, or undefined if it failed or was cancelled. */
  const run = useCallback(
    async <T>(
      file: File,
      send: (analysis: AudioAnalysis | null, options: UploadOptions) => Promise<T>,
    ): Promise<T | undefined> => {
      const controller = new AbortController();
      abortRef.current = controller;
      setError(null);
      setPhase({ kind: "analyzing" });
      try {
        const analysis = await analyzeAudio(file);
        if (controller.signal.aborted) return undefined; // cancelled while decoding
        setPhase({ kind: "uploading", fraction: 0 });
        return await send(analysis, {
          signal: controller.signal,
          onProgress: ({ fraction }) =>
            setPhase(fraction >= 1 ? { kind: "saving" } : { kind: "uploading", fraction }),
        });
      } catch (err) {
        if (!isAbort(err)) {
          setError(errorMessage(err));
          setPhase({ kind: "idle" });
        }
        return undefined;
      } finally {
        if (abortRef.current === controller) abortRef.current = null;
      }
    },
    [],
  );

  const cancel = useCallback(() => {
    abortRef.current?.abort();
    setPhase({ kind: "idle" });
  }, []);

  const clearError = useCallback(() => setError(null), []);

  return { phase, busy: phase.kind !== "idle", error, clearError, run, cancel };
}
