import { useMemo, useState } from "react";

interface CoverArtProps {
  demoId: string;
  coverUrl: string | null;
  /** Size and rounding, e.g. "size-12 rounded". */
  className?: string;
}

/**
 * A demo's cover image. Without one (or if it fails to load) it draws
 * "strata": bands of rock in one mineral hue, generated from the demo's id,
 * so every demo keeps a stable, recognisable tile without any upload.
 */
export function CoverArt({ demoId, coverUrl, className = "" }: CoverArtProps) {
  const [failedUrl, setFailedUrl] = useState<string | null>(null);

  if (coverUrl && coverUrl !== failedUrl) {
    return (
      <img
        src={coverUrl}
        alt=""
        loading="lazy"
        decoding="async"
        onError={() => setFailedUrl(coverUrl)}
        className={`shrink-0 bg-raised object-cover ${className}`}
      />
    );
  }
  return <Strata seed={demoId} className={className} />;
}

// Hues (OKLCH degrees) of ochre, cinnabar, malachite, verdigris, azurite and amethyst.
const MINERAL_HUES = [78, 32, 152, 190, 250, 305] as const;

/** FNV-1a: a small, stable string hash. */
function hash(text: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

/** mulberry32: a tiny seeded random generator, 0 <= n < 1. */
function seededRandom(seed: number): () => number {
  let a = seed;
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

interface Band {
  y: number;
  height: number;
  fill: string;
}

function strataBands(seed: string): Band[] {
  const random = seededRandom(hash(seed));
  const hue = MINERAL_HUES[Math.floor(random() * MINERAL_HUES.length)] ?? MINERAL_HUES[0];
  const count = 5 + Math.floor(random() * 3);
  const weights = Array.from({ length: count }, () => 0.35 + random());
  const total = weights.reduce((sum, w) => sum + w, 0);

  const bands: Band[] = [];
  let y = 0;
  for (const weight of weights) {
    const height = (weight / total) * 100;
    const lightness = 0.3 + random() * 0.42;
    const chroma = 0.05 + random() * 0.07;
    bands.push({ y, height, fill: `oklch(${lightness.toFixed(3)} ${chroma.toFixed(3)} ${hue})` });
    y += height;
  }
  return bands;
}

export function Strata({ seed, className = "" }: { seed: string; className?: string }) {
  const bands = useMemo(() => strataBands(seed), [seed]);
  return (
    <svg
      viewBox="0 0 100 100"
      preserveAspectRatio="none"
      aria-hidden="true"
      focusable="false"
      className={`shrink-0 overflow-hidden bg-raised ${className}`}
    >
      {bands.map((band) => (
        // +0.5 overlaps the next band so no hairline gap shows between them.
        <rect key={band.y} x="0" y={band.y} width="100" height={band.height + 0.5} fill={band.fill} />
      ))}
    </svg>
  );
}
