import type { DemoSummary, VersionSummary } from "../api/client";
import type { Track } from "../context/PlayerContext";

/** What the player needs to play one version of a demo. */
export function trackFor(demo: DemoSummary, version: VersionSummary): Track {
  return {
    demoId: demo.id,
    demoTitle: demo.title,
    coverUrl: demo.cover_url,
    versionId: version.id,
    versionNumber: version.version_number,
    versionLabel: version.label,
    durationHint: version.duration_sec,
  };
}
