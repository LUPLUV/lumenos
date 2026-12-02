import * as React from "react";
import { cn } from "@/lib/utils";

/** Section heading inside the encoder area. */
export function EncoderSection({
  title,
  modified,
  actions,
  children,
}: {
  title: string;
  /** Some attribute of this section is in the programmer for the selection. */
  modified?: boolean;
  actions?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section className="rounded-md border border-border bg-card/60 p-2.5">
      <div className="mb-2 flex items-center gap-1.5">
        <span
          className={cn(
            "size-1.5 rounded-full",
            modified ? "bg-primary shadow-[0_0_6px_var(--primary)]" : "bg-muted-foreground/25",
          )}
          title={modified ? "Programmer holds values for this attribute" : undefined}
        />
        <span
          className={cn(
            "text-[10px] font-bold uppercase tracking-widest",
            modified ? "text-primary" : "text-muted-foreground",
          )}
        >
          {title}
        </span>
        <div className="ml-auto flex items-center gap-1">{actions}</div>
      </div>
      {children}
    </section>
  );
}

/**
 * Horizontal encoder: drag, wheel (Shift = fine), double-click toggles 0/full.
 * Shows "mixed" when the selection disagrees and amber when the value is in
 * the programmer.
 */
export function AttrSlider({
  label,
  value,
  onChange,
  format = (v) => `${Math.round(v * 100)}%`,
  color,
  disabled,
}: {
  label: string;
  value: number | "mixed" | undefined;
  onChange: (v: number) => void;
  format?: (v: number) => string;
  color?: string;
  disabled?: boolean;
}) {
  const track = React.useRef<HTMLDivElement>(null);
  const [drag, setDrag] = React.useState<number | null>(null);
  const shown = drag ?? (typeof value === "number" ? value : undefined);
  const set = (v: number) => {
    const c = Math.max(0, Math.min(1, v));
    setDrag((d) => (d === null ? d : c));
    onChange(c);
  };
  const fromEvent = (e: React.PointerEvent) => {
    const r = track.current!.getBoundingClientRect();
    return (e.clientX - r.left) / r.width;
  };
  const modified = value !== undefined;
  return (
    <div className={cn("flex items-center gap-2", disabled && "pointer-events-none opacity-40")}>
      <span
        className={cn(
          "w-14 shrink-0 truncate text-[10px] font-semibold uppercase tracking-wide",
          modified ? "text-primary" : "text-muted-foreground",
        )}
      >
        {label}
      </span>
      <div
        ref={track}
        className="relative h-5 flex-1 cursor-ew-resize touch-none rounded-sm bg-fader-track"
        onPointerDown={(e) => {
          (e.target as HTMLElement).setPointerCapture(e.pointerId);
          const v = fromEvent(e);
          setDrag(v);
          set(v);
        }}
        onPointerMove={(e) => drag !== null && set(fromEvent(e))}
        onPointerUp={() => setDrag(null)}
        onPointerCancel={() => setDrag(null)}
        onDoubleClick={() => set((shown ?? 0) < 1 ? 1 : 0)}
        onWheel={(e) => set((shown ?? 0) + (e.deltaY < 0 ? 1 : -1) * (e.shiftKey ? 0.001 : 0.01))}
      >
        {shown !== undefined && (
          <div
            className="absolute inset-y-0 left-0 rounded-sm opacity-80"
            style={{
              width: `${shown * 100}%`,
              background: color ?? (modified ? "var(--fader-fill)" : "var(--muted-foreground)"),
            }}
          />
        )}
        {value === "mixed" && drag === null && (
          <span className="absolute inset-0 flex items-center justify-center text-[9px] uppercase tracking-widest text-muted-foreground">
            mixed
          </span>
        )}
      </div>
      <span className="w-11 shrink-0 text-right font-mono text-[11px]">
        {shown !== undefined ? format(shown) : value === "mixed" ? "··" : "—"}
      </span>
    </div>
  );
}

/** Small pill button (chip). */
export function Chip({ active, children, className, ...props }: { active?: boolean } & React.ComponentProps<"button">) {
  return (
    <button
      {...props}
      className={cn(
        "h-6 cursor-pointer rounded-sm border px-2 text-[10px] font-semibold tracking-wide transition-colors disabled:cursor-not-allowed disabled:opacity-40",
        active
          ? "border-primary bg-primary/15 text-primary"
          : "border-border bg-secondary text-muted-foreground hover:text-foreground",
        className,
      )}
    >
      {children}
    </button>
  );
}
