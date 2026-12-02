import * as React from "react";
import { create } from "zustand";
import { TimelineService, TrackKind, type Timeline } from "@/lib/api";
import { errorMessage } from "@/lib/utils";
import { useConsole } from "@/store/console";
import { useTimeline } from "@/store/timeline";

interface TimelineAudioState {
  muted: boolean;
  toggleMute: () => void;
  setMuted: (muted: boolean) => void;
}

export const useTimelineAudioStore = create<TimelineAudioState>((set) => ({
  muted: false,
  toggleMute: () => set((s) => ({ muted: !s.muted })),
  setMuted: (muted) => set({ muted }),
}));

/* ----------------------------------------------------- Web Audio context */

let sharedCtx: AudioContext | null = null;
let sharedMaster: GainNode | null = null;
let unlockRegistered = false;

function getAudioContext(): { ctx: AudioContext; master: GainNode } {
  if (!sharedCtx) {
    const AudioCtx =
      window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    sharedCtx = new AudioCtx();
    sharedMaster = sharedCtx.createGain();
    sharedMaster.gain.value = useTimelineAudioStore.getState().muted ? 0 : 1;
    sharedMaster.connect(sharedCtx.destination);
  }
  if (!unlockRegistered && typeof window !== "undefined") {
    unlockRegistered = true;
    const unlock = () => {
      if (sharedCtx && sharedCtx.state === "suspended") {
        void sharedCtx.resume().catch(() => {});
      }
    };
    window.addEventListener("pointerdown", unlock, { capture: true, passive: true });
    window.addEventListener("keydown", unlock, { capture: true, passive: true });
  }
  return { ctx: sharedCtx, master: sharedMaster! };
}

/** Ensures the Web Audio context is resumed (call from user gestures like Play). */
export function unlockTimelineAudio() {
  const { ctx } = getAudioContext();
  if (ctx.state === "suspended") {
    void ctx.resume().catch(() => {});
  }
}

/* ----------------------------------------------------------- asset cache */

export type AudioAsset =
  | {
      kind: "buffer";
      path: string;
      buffer: AudioBuffer;
      durationMs: number;
      peaks: number[];
    }
  | {
      kind: "element";
      path: string;
      blobUrl: string;
      durationMs: number;
      peaks: null;
    };

const assetPromises = new Map<string, Promise<AudioAsset>>();
const assetResolved = new Map<string, AudioAsset>();
const peakListeners = new Map<string, Set<() => void>>();
const notifiedErrors = new Set<string>();

function notifyPeakListeners(path: string) {
  const set = peakListeners.get(path);
  if (!set) return;
  for (const fn of set) fn();
}

function base64ToArrayBuffer(b64: string): ArrayBuffer {
  const bin = atob(b64);
  const ab = new ArrayBuffer(bin.length);
  const bytes = new Uint8Array(ab);
  for (let i = 0; i < bin.length; i++) {
    bytes[i] = bin.charCodeAt(i);
  }
  return ab;
}

function computePeaks(buffer: AudioBuffer, buckets = 200): number[] {
  const length = buffer.length;
  if (length === 0) return [];
  const count = Math.min(buckets, length);
  const step = length / count;
  const channels = buffer.numberOfChannels;
  const chData: Float32Array[] = [];
  for (let c = 0; c < channels; c++) {
    chData.push(buffer.getChannelData(c));
  }
  const peaks = new Array<number>(count);
  let maxPeak = 0;
  for (let i = 0; i < count; i++) {
    const start = Math.floor(i * step);
    const end = Math.min(length, Math.max(start + 1, Math.floor((i + 1) * step)));
    const stride = Math.max(1, Math.floor((end - start) / 64));
    let peak = 0;
    for (let s = start; s < end; s += stride) {
      for (let c = 0; c < channels; c++) {
        const v = Math.abs(chData[c][s]);
        if (v > peak) peak = v;
      }
    }
    peaks[i] = peak;
    if (peak > maxPeak) maxPeak = peak;
  }
  if (maxPeak > 0) {
    for (let i = 0; i < count; i++) {
      peaks[i] = peaks[i] / maxPeak;
    }
  }
  return peaks;
}

function probeElementDuration(blobUrl: string): Promise<number> {
  return new Promise((resolve) => {
    const el = new Audio();
    el.preload = "metadata";
    const done = () => {
      const dur = Number.isFinite(el.duration) && el.duration > 0 ? Math.round(el.duration * 1000) : 0;
      el.removeAttribute("src");
      el.load();
      resolve(dur);
    };
    el.addEventListener("loadedmetadata", done, { once: true });
    el.addEventListener("error", () => resolve(0), { once: true });
    el.src = blobUrl;
  });
}

/**
 * Loads and decodes a local audio file via Wails IPC (works in both dev and
 * production builds), caching the decoded AudioBuffer and waveform peaks.
 */
export function loadAudioAsset(path: string): Promise<AudioAsset> {
  const existing = assetPromises.get(path);
  if (existing) return existing;

  const promise = (async (): Promise<AudioAsset> => {
    const payload = await TimelineService.ReadAudioData(path);
    const rawBuf = base64ToArrayBuffer(payload.data);
    const { ctx } = getAudioContext();

    try {
      // Slice into a standalone ArrayBuffer because decodeAudioData detaches it.
      const buffer = await ctx.decodeAudioData(rawBuf.slice(0));
      const asset: AudioAsset = {
        kind: "buffer",
        path,
        buffer,
        durationMs: Math.max(50, Math.round(buffer.duration * 1000)),
        peaks: computePeaks(buffer),
      };
      assetResolved.set(path, asset);
      notifiedErrors.delete(path);
      notifyPeakListeners(path);
      return asset;
    } catch {
      // Fallback to Blob URL + HTMLAudioElement if Web Audio cannot decode this codec.
      const blob = new Blob([rawBuf], {
        type: payload.mime || "audio/mpeg",
      });
      const blobUrl = URL.createObjectURL(blob);
      const durationMs = (await probeElementDuration(blobUrl)) || 30_000;
      const asset: AudioAsset = {
        kind: "element",
        path,
        blobUrl,
        durationMs,
        peaks: null,
      };
      assetResolved.set(path, asset);
      notifiedErrors.delete(path);
      notifyPeakListeners(path);
      return asset;
    }
  })().catch((err) => {
    assetPromises.delete(path);
    if (!notifiedErrors.has(path)) {
      notifiedErrors.add(path);
      useConsole.getState().notify(`Audio load failed (${path.split(/[\\/]/).pop()}): ${errorMessage(err)}`, "error");
    }
    throw err;
  });

  assetPromises.set(path, promise);
  return promise;
}

/** Returns cached waveform peaks for an audio file, triggering load if needed. */
export function useAudioPeaks(path: string | undefined): number[] | null {
  const [, bump] = React.useState(0);

  React.useEffect(() => {
    if (!path) return;
    let set = peakListeners.get(path);
    if (!set) {
      set = new Set();
      peakListeners.set(path, set);
    }
    const onUpdate = () => bump((n) => n + 1);
    set.add(onUpdate);

    if (!assetResolved.has(path)) {
      void loadAudioAsset(path).catch(() => {});
    }
    return () => {
      set?.delete(onUpdate);
    };
  }, [path]);

  if (!path) return null;
  return assetResolved.get(path)?.peaks ?? null;
}

/* --------------------------------------------------- playback scheduling */

interface PlayableAudioClip {
  key: string;
  audioPath: string;
  startMs: number;
  durationMs: number;
  audioOffsetMs: number;
  fadeInMs: number;
  fadeOutMs: number;
  volume: number;
  signature: string;
}

function collectAudioClips(timeline: Timeline | undefined): PlayableAudioClip[] {
  if (!timeline) return [];
  const out: PlayableAudioClip[] = [];
  let hasTrackAudioClips = false;

  for (const tr of timeline.tracks ?? []) {
    if (tr.kind !== TrackKind.TrackAudio) continue;
    for (const c of tr.clips ?? []) {
      if (!c.audioPath) continue;
      hasTrackAudioClips = true;
      if (tr.muted) continue;
      const vol = c.volume ?? 1;
      const offset = c.audioOffsetMs ?? 0;
      out.push({
        key: `${tr.id}:${c.id}`,
        audioPath: c.audioPath,
        startMs: c.startMs,
        durationMs: c.durationMs,
        audioOffsetMs: offset,
        fadeInMs: c.fadeInMs,
        fadeOutMs: c.fadeOutMs,
        volume: vol,
        signature: `${c.audioPath}|${c.startMs}|${c.durationMs}|${offset}|${c.fadeInMs}|${c.fadeOutMs}|${vol}`,
      });
    }
  }

  // Backwards compatibility: if a legacy timeline has only top-level audioPath
  // and no audio clips on TrackAudio tracks, play it from 0.
  if (!hasTrackAudioClips && timeline.audioPath) {
    out.push({
      key: "legacy:0",
      audioPath: timeline.audioPath,
      startMs: 0,
      durationMs: timeline.durationMs,
      audioOffsetMs: 0,
      fadeInMs: 0,
      fadeOutMs: 0,
      volume: 1,
      signature: `legacy|${timeline.audioPath}|${timeline.durationMs}`,
    });
  }

  return out;
}

type ActiveVoice =
  | {
      kind: "buffer";
      signature: string;
      source: AudioBufferSourceNode;
      gain: GainNode;
      ended: boolean;
    }
  | {
      kind: "element";
      signature: string;
      el: HTMLAudioElement;
    };

function stopVoice(v: ActiveVoice) {
  if (v.kind === "buffer") {
    try {
      v.source.onended = null;
      v.source.stop();
    } catch {
      // already stopped
    }
    try {
      v.source.disconnect();
      v.gain.disconnect();
    } catch {
      // ignore
    }
  } else {
    v.el.pause();
    v.el.removeAttribute("src");
    v.el.load();
  }
}

function envelopeAt(clip: PlayableAudioClip, localMs: number): number {
  let w = 1;
  if (clip.fadeInMs > 0 && localMs < clip.fadeInMs) {
    w = Math.max(0, localMs / clip.fadeInMs);
  }
  const rem = clip.durationMs - localMs;
  if (clip.fadeOutMs > 0 && rem < clip.fadeOutMs) {
    w = Math.min(w, Math.max(0, rem / clip.fadeOutMs));
  }
  return w * clip.volume;
}

function startVoice(clip: PlayableAudioClip, asset: AudioAsset, posMs: number): ActiveVoice | null {
  const localMs = posMs - clip.startMs;
  if (localMs < 0 || localMs >= clip.durationMs) return null;
  const sourceOffsetSec = (clip.audioOffsetMs + localMs) / 1000;
  const remainingClipSec = (clip.durationMs - localMs) / 1000;

  if (asset.kind === "buffer") {
    if (sourceOffsetSec >= asset.buffer.duration || remainingClipSec <= 0.005) return null;
    const { ctx, master } = getAudioContext();
    if (ctx.state === "suspended") {
      void ctx.resume().catch(() => {});
    }

    const source = ctx.createBufferSource();
    source.buffer = asset.buffer;

    const gain = ctx.createGain();
    const now = ctx.currentTime;
    const playDur = Math.min(remainingClipSec, asset.buffer.duration - sourceOffsetSec);
    const clipEndAt = now + remainingClipSec;
    const fadeInEndAt = now + (clip.fadeInMs - localMs) / 1000;
    const fadeOutStartAt = clipEndAt - clip.fadeOutMs / 1000;

    // Schedule fade-in / hold / fade-out gain envelope.
    const startGain = envelopeAt(clip, localMs);
    gain.gain.setValueAtTime(startGain, now);
    if (clip.fadeInMs > 0 && fadeInEndAt > now) {
      const targetAtFadeInEnd =
        clip.fadeOutMs > 0 && fadeInEndAt > fadeOutStartAt
          ? envelopeAt(clip, clip.fadeInMs)
          : clip.volume;
      gain.gain.linearRampToValueAtTime(targetAtFadeInEnd, fadeInEndAt);
    }
    if (clip.fadeOutMs > 0 && clipEndAt > now) {
      if (fadeOutStartAt > now) {
        gain.gain.setValueAtTime(clip.volume, Math.max(now, fadeOutStartAt));
      }
      gain.gain.linearRampToValueAtTime(0, clipEndAt);
    }

    source.connect(gain);
    gain.connect(master);

    const voice: ActiveVoice = {
      kind: "buffer",
      signature: clip.signature,
      source,
      gain,
      ended: false,
    };
    source.onended = () => {
      voice.ended = true;
    };
    source.start(now, sourceOffsetSec, playDur);
    return voice;
  }

  // Fallback HTMLAudioElement backed by Blob URL.
  const el = new Audio(asset.blobUrl);
  el.preload = "auto";
  el.muted = useTimelineAudioStore.getState().muted;
  el.volume = Math.max(0, Math.min(1, envelopeAt(clip, localMs)));
  try {
    el.currentTime = sourceOffsetSec;
  } catch {
    // will seek once metadata ready
  }
  void el.play().catch((err) => {
    console.warn("Timeline fallback audio play failed:", err);
  });
  return {
    kind: "element",
    signature: clip.signature,
    el,
  };
}

/**
 * Multi-track audio engine synchronised with the Go timeline clock.
 * Plays all unmuted clips on `TrackAudio` sound lines (and falls back to
 * legacy `timeline.audioPath` when no audio clips exist).
 *
 * Mount once in the main console shell so audio playback persists if the user
 * switches between Timeline and Stage 3D views.
 */
export function useTimelineAudio(timeline: Timeline | undefined) {
  const transport = useTimeline((s) => s.transport);
  const muted = useTimelineAudioStore((s) => s.muted);

  const clipsRef = React.useRef<PlayableAudioClip[]>([]);
  const voicesRef = React.useRef<Map<string, ActiveVoice>>(new Map());
  const timelineIdRef = React.useRef<number>(0);

  const clips = React.useMemo(() => collectAudioClips(timeline), [timeline]);
  clipsRef.current = clips;

  // Preload all unique audio paths in the active timeline.
  const pathsKey = React.useMemo(
    () =>
      Array.from(new Set(clips.map((c) => c.audioPath)))
        .sort()
        .join("\n"),
    [clips],
  );
  React.useEffect(() => {
    if (!pathsKey) return;
    for (const p of pathsKey.split("\n")) {
      if (p) void loadAudioAsset(p).catch(() => {});
    }
  }, [pathsKey]);

  // Apply master mute immediately.
  React.useEffect(() => {
    if (sharedMaster && sharedCtx) {
      sharedMaster.gain.setValueAtTime(muted ? 0 : 1, sharedCtx.currentTime);
    }
    for (const v of voicesRef.current.values()) {
      if (v.kind === "element") {
        v.el.muted = muted;
      }
    }
  }, [muted]);

  const stopAll = React.useCallback(() => {
    for (const v of voicesRef.current.values()) {
      stopVoice(v);
    }
    voicesRef.current.clear();
  }, []);

  // Stop voices when switching timelines or unmounting.
  React.useEffect(() => {
    const id = timeline?.id ?? 0;
    if (timelineIdRef.current !== id) {
      timelineIdRef.current = id;
      stopAll();
    }
  }, [timeline?.id, stopAll]);

  React.useEffect(() => stopAll, [stopAll]);

  // Drive multi-track audio voices while playing; stop immediately on pause/stop.
  React.useEffect(() => {
    if (!transport.active || !transport.playing) {
      stopAll();
      return;
    }

    unlockTimelineAudio();

    let lastPosMs = useTimeline.getState().position();
    let lastPerfMs = performance.now();
    let raf = 0;

    const tick = () => {
      const st = useTimeline.getState();
      if (!st.transport.active || !st.transport.playing) {
        stopAll();
        return;
      }

      const nowPerf = performance.now();
      const posMs = st.position();
      const expectedPos = lastPosMs + (nowPerf - lastPerfMs);
      const jumped = Math.abs(posMs - expectedPos) > 180;
      lastPosMs = posMs;
      lastPerfMs = nowPerf;

      if (jumped) {
        stopAll();
      }

      const activeClips = clipsRef.current;
      const wantedKeys = new Set<string>();

      for (const clip of activeClips) {
        const inRange = posMs >= clip.startMs && posMs < clip.startMs + clip.durationMs;
        if (!inRange) continue;
        wantedKeys.add(clip.key);

        const existing = voicesRef.current.get(clip.key);
        if (existing) {
          // Restart if the clip parameters changed while playing.
          if (existing.signature !== clip.signature) {
            stopVoice(existing);
            voicesRef.current.delete(clip.key);
          } else if (existing.kind === "element") {
            const localMs = posMs - clip.startMs;
            const targetSec = (clip.audioOffsetMs + localMs) / 1000;
            existing.el.volume = Math.max(0, Math.min(1, envelopeAt(clip, localMs)));
            existing.el.muted = useTimelineAudioStore.getState().muted;
            if (Math.abs(existing.el.currentTime - targetSec) > 0.15 && !existing.el.seeking) {
              try {
                existing.el.currentTime = targetSec;
              } catch {
                // ignore
              }
            }
            if (existing.el.paused && (!Number.isFinite(existing.el.duration) || targetSec < existing.el.duration)) {
              void existing.el.play().catch(() => {});
            }
            continue;
          } else {
            // Buffer voice is still scheduled & playing smoothly.
            continue;
          }
        }

        const asset = assetResolved.get(clip.audioPath);
        if (!asset) {
          // Still loading — kick off load if needed and start on the next frame once ready.
          void loadAudioAsset(clip.audioPath).catch(() => {});
          continue;
        }

        const voice = startVoice(clip, asset, posMs);
        if (voice) {
          voicesRef.current.set(clip.key, voice);
        }
      }

      // Stop any voice whose clip is no longer in range or was muted/deleted.
      for (const [key, voice] of voicesRef.current.entries()) {
        if (!wantedKeys.has(key)) {
          stopVoice(voice);
          voicesRef.current.delete(key);
        }
      }

      raf = requestAnimationFrame(tick);
    };

    tick();
    return () => {
      cancelAnimationFrame(raf);
      stopAll();
    };
  }, [transport.active, transport.playing, transport.timelineId, transport.positionMs, stopAll]);
}
