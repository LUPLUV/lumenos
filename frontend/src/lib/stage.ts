// Pure geometry for the 2D stage plot. World units are metres: X to the right,
// Y towards the audience (downstage), origin at downstage centre. Rotation is
// in degrees, clockwise on screen, 0 = facing the audience.

export interface Point {
  x: number;
  y: number;
}

export interface Placed extends Point {
  id: number;
  rotation: number;
}

/** Grid used for snapping while dragging. */
export const SNAP_STEP = 0.25;
/** Default distance between fixtures for the arrange/place tools. */
export const SPACING = 1;

/** Decorative stage outline (metres). */
export const STAGE = { left: -6, right: 6, top: -8, bottom: 0 };

export const snap = (v: number, step = SNAP_STEP) => Math.round(v / step) * step;
/** Rounds to millimetres so floats stay tidy in the show file. */
export const tidy = (v: number) => Math.round(v * 1000) / 1000 + 0;
export const normAngle = (a: number) => tidy(((a % 360) + 360) % 360);

/** Rotation that makes a fixture at the origin face along (dx, dy). */
export function facing(dx: number, dy: number): number {
  return normAngle((Math.atan2(-dx, dy) * 180) / Math.PI);
}

/** Unit vector a fixture with the given rotation faces. */
export function direction(rotation: number): Point {
  const r = (rotation * Math.PI) / 180;
  return { x: -Math.sin(r), y: Math.cos(r) };
}

export function bounds(pts: Point[]) {
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (const p of pts) {
    minX = Math.min(minX, p.x);
    minY = Math.min(minY, p.y);
    maxX = Math.max(maxX, p.x);
    maxY = Math.max(maxY, p.y);
  }
  return { minX, minY, maxX, maxY, cx: (minX + maxX) / 2, cy: (minY + maxY) / 2 };
}

export type AlignMode = "left" | "hcenter" | "right" | "top" | "vcenter" | "bottom";

export function align(items: Placed[], mode: AlignMode): Placed[] {
  const b = bounds(items);
  return items.map((p) => {
    switch (mode) {
      case "left":
        return { ...p, x: b.minX };
      case "hcenter":
        return { ...p, x: tidy(b.cx) };
      case "right":
        return { ...p, x: b.maxX };
      case "top":
        return { ...p, y: b.minY };
      case "vcenter":
        return { ...p, y: tidy(b.cy) };
      case "bottom":
        return { ...p, y: b.maxY };
    }
  });
}

/** Evenly spaces fixtures between the outermost two along one axis. */
export function distribute(items: Placed[], axis: "x" | "y"): Placed[] {
  if (items.length < 3) return items;
  const sorted = [...items].sort((a, b) => a[axis] - b[axis] || a.id - b.id);
  const first = sorted[0][axis];
  const step = (sorted[sorted.length - 1][axis] - first) / (sorted.length - 1);
  return sorted.map((p, i) => ({ ...p, [axis]: tidy(first + i * step) }));
}

/** Lays fixtures out in rows of `cols`, ordered by fixture ID, centred on `center`. */
export function grid(items: Placed[], cols: number, center: Point, spacing = SPACING): Placed[] {
  const sorted = [...items].sort((a, b) => a.id - b.id);
  const rows = Math.ceil(sorted.length / cols);
  const width = (Math.min(cols, sorted.length) - 1) * spacing;
  const height = (rows - 1) * spacing;
  const x0 = snap(center.x - width / 2);
  const y0 = snap(center.y - height / 2);
  return sorted.map((p, i) => ({
    ...p,
    x: tidy(x0 + (i % cols) * spacing),
    y: tidy(y0 + Math.floor(i / cols) * spacing),
  }));
}

/** Single row, ordered by fixture ID, centred on the selection. */
export function row(items: Placed[]): Placed[] {
  const b = bounds(items);
  return grid(items, items.length, { x: b.cx, y: b.cy });
}

/** Squarish grid, centred on the selection. */
export function block(items: Placed[]): Placed[] {
  const b = bounds(items);
  return grid(items, Math.ceil(Math.sqrt(items.length)), { x: b.cx, y: b.cy });
}

/** Circle around the selection centre; every fixture faces the centre. */
export function circle(items: Placed[]): Placed[] {
  const b = bounds(items);
  const sorted = [...items].sort((a, b) => a.id - b.id);
  const n = sorted.length;
  const radius = Math.max(1.5, (n * SPACING) / (2 * Math.PI));
  return sorted.map((p, i) => {
    // Start at the top (upstage) and go clockwise.
    const a = -Math.PI / 2 + (i / n) * 2 * Math.PI;
    const x = b.cx + Math.cos(a) * radius;
    const y = b.cy + Math.sin(a) * radius;
    return { ...p, x: tidy(x), y: tidy(y), rotation: facing(b.cx - x, b.cy - y) };
  });
}

/**
 * Positions for fixtures that are being placed on the plot: rows of up to
 * `perRow`, the first one at `start`, going right then downstage.
 */
export function placeAt(ids: number[], start: Point, perRow = 10, spacing = SPACING): Placed[] {
  return ids.map((id, i) => ({
    id,
    x: tidy(start.x + (i % perRow) * spacing),
    y: tidy(start.y + Math.floor(i / perRow) * spacing),
    rotation: 0,
  }));
}
