/**
 * Coalesces high-frequency updates (fader drags, wheel events) so that at
 * most one call per key is sent to the backend per animation frame, always
 * carrying the latest value.
 *
 * Flushing is driven by requestAnimationFrame, with a timer as a fallback:
 * browsers pause animation frames for hidden or occluded windows (e.g. the
 * console behind the detached 3D window), and a value must never get stuck.
 */
export function createCoalescer<V>(send: (key: string, value: V) => void, maxDelayMs = 50) {
  const pending = new Map<string, V>();
  let raf = 0;
  let timer: ReturnType<typeof setTimeout> | null = null;

  const flush = () => {
    if (raf) cancelAnimationFrame(raf);
    if (timer) clearTimeout(timer);
    raf = 0;
    timer = null;
    const items = [...pending];
    pending.clear();
    for (const [k, v] of items) send(k, v);
  };

  return (key: string, value: V) => {
    pending.set(key, value);
    if (!raf && !timer) {
      raf = requestAnimationFrame(flush);
      timer = setTimeout(flush, maxDelayMs);
    }
  };
}
