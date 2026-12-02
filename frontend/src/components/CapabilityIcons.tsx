import { Compass, RotateCcw, RotateCw, Square, Waves } from "lucide-react";
import type { Capability } from "@/lib/api";
import { cn } from "@/lib/utils";

/** Renders a visual swatch for a ColorWheel capability (solid, split 2-color, or CW/CCW scroll). */
export function ColorWheelSwatch({
  cap,
  size = 16,
  className,
}: {
  cap: Pick<Capability, "color" | "color2" | "wheelMode" | "description">;
  size?: number;
  className?: string;
}) {
  const mode = cap.wheelMode || (cap.color2 ? "split" : cap.color ? "solid" : "scroll_cw");
  const isScroll = mode === "scroll_cw" || mode === "scroll_ccw";

  if (isScroll) {
    return (
      <span
        className={cn(
          "relative inline-flex shrink-0 items-center justify-center rounded-full border border-black/50",
          className,
        )}
        style={{
          width: size,
          height: size,
          background: "conic-gradient(#ff2222, #ffee22, #22ee44, #22ccff, #4444ff, #ff22cc, #ff2222)",
        }}
      >
        <span className="flex size-[62%] items-center justify-center rounded-full bg-background/85 text-foreground">
          {mode === "scroll_ccw" ? (
            <RotateCcw style={{ width: size * 0.48, height: size * 0.48 }} />
          ) : (
            <RotateCw style={{ width: size * 0.48, height: size * 0.48 }} />
          )}
        </span>
      </span>
    );
  }

  if (mode === "split") {
    const c1 = cap.color || "#ff2020";
    const c2 = cap.color2 || "#2060ff";
    return (
      <span
        className={cn("inline-block shrink-0 rounded-full border border-black/50", className)}
        style={{
          width: size,
          height: size,
          background: `linear-gradient(135deg, ${c1} 50%, ${c2} 50%)`,
        }}
      />
    );
  }

  return (
    <span
      className={cn("inline-block shrink-0 rounded-full border border-black/50", className)}
      style={{
        width: size,
        height: size,
        background: cap.color || "#ffffff",
      }}
    />
  );
}

/** Deterministic pseudo-random helper for scattered prism facets. */
function hash01(seed: number): number {
  const x = Math.sin(seed * 12.9898 + 78.233) * 43758.5453;
  return x - Math.floor(x);
}

/** Computes normalized [-1..1] (x, y) facet positions for a prism pattern. */
export function prismFacetPositions(kind: string | undefined, facets: number): [number, number][] {
  const n = Math.max(1, Math.min(32, facets || 3));
  if (!kind || kind === "none") return [[0, 0]];
  if (kind === "linear") {
    if (n === 1) return [[0, 0]];
    const pts: [number, number][] = [];
    for (let i = 0; i < n; i++) {
      const t = (i / (n - 1)) * 2 - 1;
      pts.push([t * 0.72, 0]);
    }
    return pts;
  }
  if (kind === "random") {
    const pts: [number, number][] = [];
    for (let i = 0; i < n; i++) {
      const angle = hash01(i * 7 + n * 13) * Math.PI * 2;
      const radius = Math.sqrt(hash01(i * 19 + n * 5 + 3)) * 0.74;
      pts.push([Math.cos(angle) * radius, Math.sin(angle) * radius]);
    }
    return pts;
  }
  // circular
  const pts: [number, number][] = [];
  for (let i = 0; i < n; i++) {
    const angle = (i / n) * Math.PI * 2 - Math.PI / 2;
    pts.push([Math.cos(angle) * 0.58, Math.sin(angle) * 0.58]);
  }
  return pts;
}

/** Renders a Prism capability icon (uploaded image or vector facet pattern). */
export function PrismIcon({
  cap,
  size = 20,
  className,
}: {
  cap: Pick<Capability, "prismKind" | "prismFacets" | "image" | "description">;
  size?: number;
  className?: string;
}) {
  if (cap.image) {
    return (
      <img
        src={cap.image}
        alt={cap.description}
        className={cn("shrink-0 rounded-xs border border-border/60 bg-black object-contain", className)}
        style={{ width: size, height: size }}
      />
    );
  }
  const kind = cap.prismKind || "none";
  const facets = cap.prismFacets || (kind === "circular" ? 3 : kind === "linear" ? 5 : kind === "random" ? 8 : 1);
  const pts = prismFacetPositions(kind, facets);
  const r = kind === "none" ? 3.2 : facets > 10 ? 1.4 : facets > 5 ? 1.8 : 2.3;

  return (
    <svg
      viewBox="-12 -12 24 24"
      width={size}
      height={size}
      className={cn("shrink-0 rounded-xs border border-border/60 bg-black text-foreground", className)}
    >
      {kind === "none" ? (
        <circle cx={0} cy={0} r={4.5} fill="none" stroke="currentColor" strokeWidth={1.4} opacity={0.75} />
      ) : (
        pts.map(([x, y], i) => <circle key={i} cx={x * 10} cy={y * 10} r={r} fill="currentColor" />)
      )}
    </svg>
  );
}

/** Renders a small icon for a RotationMode (stop, index, cw, ccw, shake). */
export function RotationModeIcon({ mode, className }: { mode?: string; className?: string }) {
  const cls = cn("size-3 shrink-0", className);
  switch (mode) {
    case "cw":
      return <RotateCw className={cls} />;
    case "ccw":
      return <RotateCcw className={cls} />;
    case "index":
      return <Compass className={cls} />;
    case "shake":
      return <Waves className={cls} />;
    default:
      return <Square className={cls} />;
  }
}
