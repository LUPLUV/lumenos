// Mutable, non-reactive mirror of the DMX output for render loops.
//
// The Zustand store keeps an immutable copy of every universe for React
// components (faders, meters). Animation loops such as the 3D visualizer must
// not subscribe to that – it changes ~30 times per second and would re-render
// the whole scene. Instead they read this buffer every frame: one stable
// Uint8Array per universe, overwritten in place when an engine frame arrives.

/** Slots in a DMX512 universe. */
export const CHANNELS_PER_UNIVERSE = 512;

const universes = new Map<number, Uint8Array>();

/**
 * Stable buffer of a universe (1-based); created zero-filled on first use.
 * The returned array keeps receiving updates, so callers may cache it.
 */
export function liveUniverse(universe: number): Uint8Array {
  let buf = universes.get(universe);
  if (!buf) {
    buf = new Uint8Array(CHANNELS_PER_UNIVERSE);
    universes.set(universe, buf);
  }
  return buf;
}

/** Copies output values (0..255) of a universe into its live buffer. */
export function writeLiveUniverse(universe: number, values: ArrayLike<number>) {
  const buf = liveUniverse(universe);
  const n = Math.min(values.length, CHANNELS_PER_UNIVERSE);
  for (let i = 0; i < n; i++) buf[i] = values[i];
}
