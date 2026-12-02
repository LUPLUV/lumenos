import * as React from "react";
import { cn, formatPercent } from "@/lib/utils";

export interface FaderProps {
  /** Normalised value 0..1, or undefined when the fader is not active. */
  value: number | undefined;
  onChange: (v: number) => void;
  /** DMX output feedback 0..255 from the engine (meter next to the track). */
  output?: number;
  label: React.ReactNode;
  sublabel?: React.ReactNode;
  topLabel?: React.ReactNode;
  color?: string;
  height?: number;
  width?: number;
  disabled?: boolean;
  /** Show the value with 16-bit precision. */
  fine?: boolean;
  className?: string;
}

const clamp = (v: number) => (v < 0 ? 0 : v > 1 ? 1 : v);

/**
 * Vertical console fader.
 *  - drag: absolute position; hold Shift for fine (1/10) relative movement
 *  - wheel: ±1% (Shift: ±0.1%)
 *  - double-click: toggle Full / Zero
 *  - arrows / PageUp / PageDown / Home / End when focused
 * While dragging, the local value is shown so that delayed backend feedback
 * never makes the fader jump.
 */
export const Fader = React.memo(function Fader({
  value,
  onChange,
  output,
  label,
  sublabel,
  topLabel,
  color = "var(--fader-fill)",
  height = 220,
  width = 46,
  disabled,
  fine,
  className,
}: FaderProps) {
  const trackRef = React.useRef<HTMLDivElement>(null);
  const [drag, setDrag] = React.useState<number | null>(null);
  const lastY = React.useRef(0);

  const active = value !== undefined;
  const shown = drag ?? value ?? 0;

  const fromY = (clientY: number) => {
    const r = trackRef.current!.getBoundingClientRect();
    return clamp(1 - (clientY - r.top) / r.height);
  };

  const commit = (v: number) => {
    const c = clamp(v);
    setDrag((d) => (d === null ? d : c));
    onChange(c);
  };

  const onPointerDown = (e: React.PointerEvent) => {
    if (disabled || e.button !== 0) return;
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    lastY.current = e.clientY;
    const v = e.shiftKey ? shown : fromY(e.clientY);
    setDrag(v);
    onChange(v);
  };
  const onPointerMove = (e: React.PointerEvent) => {
    if (drag === null) return;
    let v: number;
    if (e.shiftKey) {
      const h = trackRef.current!.getBoundingClientRect().height;
      v = clamp(drag - (e.clientY - lastY.current) / h / 10);
    } else {
      v = fromY(e.clientY);
    }
    lastY.current = e.clientY;
    setDrag(v);
    onChange(v);
  };
  const endDrag = () => setDrag(null);

  const onWheel = (e: React.WheelEvent) => {
    if (disabled) return;
    const step = e.shiftKey ? 0.001 : 0.01;
    commit(shown + (e.deltaY < 0 ? step : -step));
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (disabled) return;
    const step = e.shiftKey ? 0.001 : 0.01;
    const map: Record<string, number> = {
      ArrowUp: shown + step,
      ArrowRight: shown + step,
      ArrowDown: shown - step,
      ArrowLeft: shown - step,
      PageUp: shown + 0.1,
      PageDown: shown - 0.1,
      Home: 1,
      End: 0,
    };
    if (e.key in map) {
      e.preventDefault();
      commit(map[e.key]);
    }
  };

  const pct = shown * 100;
  const outPct = output !== undefined ? (output / 255) * 100 : undefined;
  const display = fine ? (shown * 100).toFixed(1) : formatPercent(shown);

  return (
    <div
      className={cn(
        "flex shrink-0 flex-col items-center gap-1 rounded-md border border-border bg-card px-1 pt-1.5 pb-1",
        !active && "opacity-75",
        disabled && "pointer-events-none opacity-40",
        className,
      )}
      style={{ width }}
    >
      {topLabel !== undefined && (
        <div className="w-full truncate text-center font-mono text-[10px] text-muted-foreground">{topLabel}</div>
      )}
      <div
        className={cn(
          "font-mono text-[12px] font-bold leading-none",
          active ? "text-foreground" : "text-muted-foreground/60",
        )}
      >
        {active || drag !== null ? display : "--"}
      </div>

      <div className="relative flex gap-[3px]" style={{ height }}>
        {/* track */}
        <div
          ref={trackRef}
          role="slider"
          tabIndex={disabled ? -1 : 0}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(pct)}
          className="relative w-[18px] cursor-ns-resize touch-none rounded-sm bg-fader-track ring-1 ring-border outline-none focus-visible:ring-ring"
          onPointerDown={onPointerDown}
          onPointerMove={onPointerMove}
          onPointerUp={endDrag}
          onPointerCancel={endDrag}
          onLostPointerCapture={endDrag}
          onWheel={onWheel}
          onKeyDown={onKeyDown}
          onDoubleClick={() => commit(shown > 0.5 ? 0 : 1)}
        >
          {/* scale ticks */}
          {[0.25, 0.5, 0.75].map((t) => (
            <div key={t} className="absolute right-0 left-0 h-px bg-white/5" style={{ bottom: `${t * 100}%` }} />
          ))}
          <div
            className="absolute right-0 bottom-0 left-0 rounded-sm"
            style={{ height: `${pct}%`, background: color, opacity: active ? 0.85 : 0.3 }}
          />
          {/* thumb */}
          <div
            className="absolute -right-[5px] -left-[5px] h-[10px] rounded-[3px] border border-black/60 bg-gradient-to-b from-zinc-200 to-zinc-400 shadow-md"
            style={{ bottom: `calc(${pct}% - 5px)` }}
          >
            <div className="absolute top-1/2 right-[3px] left-[3px] h-px -translate-y-1/2 bg-black/70" />
          </div>
        </div>

        {/* output meter */}
        {outPct !== undefined && (
          <div className="relative w-[5px] overflow-hidden rounded-sm bg-fader-track ring-1 ring-border" title="DMX output">
            <div
              className="absolute right-0 bottom-0 left-0 bg-level transition-[height] duration-75"
              style={{ height: `${outPct}%` }}
            />
          </div>
        )}
      </div>

      {output !== undefined && (
        <div className="font-mono text-[10px] leading-none text-level/80" title="DMX output value">
          {output.toString().padStart(3, "0")}
        </div>
      )}
      <div className="w-full truncate text-center text-[10px] font-bold uppercase tracking-wide" title={String(label)}>
        {label}
      </div>
      {sublabel !== undefined && (
        <div className="w-full truncate text-center font-mono text-[9px] text-muted-foreground">{sublabel}</div>
      )}
    </div>
  );
});
