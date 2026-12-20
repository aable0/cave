// Waveform peak extraction, done once in the browser before an upload.
// The result is stored with the version, so no device ever has to decode
// the audio again just to draw it.
//
// This is the only place the Web Audio API is used, and only to DECODE a
// file. The context is never resumed and nothing is connected to it:
// playback always goes through the <audio> element.

/** How many values a stored waveform has. */
export const PEAK_COUNT = 250;

export interface AudioAnalysis {
  /** Length of the audio in seconds. */
  durationSec: number;
  /** PEAK_COUNT (or fewer, for very short files) values from 0 to 1. */
  peaks: number[];
}

type AudioContextConstructor = typeof AudioContext;

function audioContextConstructor(): AudioContextConstructor | null {
  const scope = window as typeof window & { webkitAudioContext?: AudioContextConstructor };
  return scope.AudioContext ?? scope.webkitAudioContext ?? null;
}

/** decodeAudioData for both its promise form and old Safari's callback form. */
function decode(context: AudioContext, data: ArrayBuffer): Promise<AudioBuffer> {
  return new Promise<AudioBuffer>((resolve, reject) => {
    const pending = context.decodeAudioData(data, resolve, reject) as Promise<AudioBuffer> | undefined;
    pending?.then(resolve, reject);
  });
}

/** Lets the browser paint (the "Analyzing audio…" status) during a long loop. */
const yieldToBrowser = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

/**
 * Reduces decoded audio to `count` values between 0 and 1.
 *
 * Each value is the RMS of the absolute amplitude over one equal slice of
 * the file, across all channels, divided by the loudest slice. RMS follows
 * loudness, so a limited master still shows its sections; the plain maximum
 * of each slice would draw most finished tracks as a solid block.
 *
 * Returns null for audio with no samples.
 */
export async function computePeaks(buffer: AudioBuffer, count: number = PEAK_COUNT): Promise<number[] | null> {
  const frames = buffer.length;
  const buckets = Math.min(count, frames);
  if (buckets <= 0 || buffer.numberOfChannels <= 0) return null;

  const channels: Float32Array[] = [];
  for (let c = 0; c < buffer.numberOfChannels; c++) channels.push(buffer.getChannelData(c));

  const levels = new Array<number>(buckets);
  let loudest = 0;
  for (let b = 0; b < buckets; b++) {
    const start = Math.floor((b * frames) / buckets);
    const end = Math.max(start + 1, Math.floor(((b + 1) * frames) / buckets));
    let sumOfSquares = 0;
    for (const samples of channels) {
      for (let i = start; i < end; i++) {
        const sample = samples[i]!; // i < frames, always in range
        sumOfSquares += sample * sample;
      }
    }
    const level = Math.sqrt(sumOfSquares / ((end - start) * channels.length));
    levels[b] = level;
    if (level > loudest) loudest = level;
    if (b % 25 === 24) await yieldToBrowser();
  }

  // Silence: every level is 0. Keep the zeros rather than divide by zero.
  const scale = loudest > 0 ? 1 / loudest : 0;
  const peaks = levels.map((level) => Math.round(Math.min(1, level * scale) * 1000) / 1000);
  return peaks.every(Number.isFinite) ? peaks : null;
}

/**
 * Decodes an audio file and returns its duration and waveform peaks, or
 * null if that is not possible for any reason (no Web Audio API, a file the
 * browser cannot decode, not enough memory). It never throws: an upload
 * must go ahead without a waveform rather than fail because of this step.
 */
export async function analyzeAudio(file: File): Promise<AudioAnalysis | null> {
  const AudioContextClass = audioContextConstructor();
  if (!AudioContextClass) return null;

  let context: AudioContext | null = null;
  try {
    const data = await file.arrayBuffer();
    context = new AudioContextClass();
    const buffer = await decode(context, data);
    const durationSec = buffer.duration;
    if (!Number.isFinite(durationSec) || durationSec <= 0) return null;
    const peaks = await computePeaks(buffer);
    if (!peaks) return null;
    return { durationSec: Math.round(durationSec * 1000) / 1000, peaks };
  } catch {
    return null;
  } finally {
    // Browsers allow only a handful of live AudioContexts, and an open one
    // can hold the audio hardware. Close it whatever happened above.
    try {
      await context?.close();
    } catch {
      // Already closed, or the browser refused: nothing left to release.
    }
  }
}

/**
 * Fits stored peaks to the number of bars there is room to draw: the
 * maximum of each group when there are more peaks than bars, linear
 * interpolation when there are fewer.
 */
export function resamplePeaks(peaks: readonly number[], count: number): number[] {
  const source = peaks.length;
  if (count <= 0 || source === 0) return [];
  const out = new Array<number>(count);
  if (count >= source) {
    for (let i = 0; i < count; i++) {
      const position = count === 1 ? 0 : (i * (source - 1)) / (count - 1);
      const left = Math.floor(position);
      const right = Math.min(source - 1, left + 1);
      const mix = position - left;
      out[i] = (peaks[left] ?? 0) * (1 - mix) + (peaks[right] ?? 0) * mix;
    }
    return out;
  }
  for (let i = 0; i < count; i++) {
    const start = Math.floor((i * source) / count);
    const end = Math.max(start + 1, Math.floor(((i + 1) * source) / count));
    let max = 0;
    for (let j = start; j < end; j++) max = Math.max(max, peaks[j] ?? 0);
    out[i] = max;
  }
  return out;
}
