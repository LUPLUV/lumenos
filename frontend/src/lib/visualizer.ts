// Pure DMX → visual state logic for the 3D visualizer.
//
// buildRig() runs once per patched fixture (when the patch changes) and
// resolves every channel the visualizer cares about to a slot in a stable
// live DMX buffer. sampleRig() runs every animation frame and is
// allocation-free: it reads the buffer and writes into a reusable sample.

import { ChannelType, type Channel, type PatchEntry } from "@/lib/api";
import { CHANNELS_PER_UNIVERSE, liveUniverse } from "@/lib/liveDmx";

export type FixtureKind = "moving-head" | "wash" | "par" | "dimmer";

/** Fallback movement ranges (the backend sends each fixture's own). */
export const PAN_RANGE_DEG = 540;
export const TILT_RANGE_DEG = 270;
/**
 * Height of the tilt axis above the mounting point of the moving-head model.
 * Must match kinematics.HeadPivot in Go so aiming lands exactly.
 */
export const HEAD_PIVOT = 0.38;

const DEG = Math.PI / 180;

/** A resolved channel: coarse slot index (0-based) and optional fine slot. */
interface Slot {
  buf: Uint8Array;
  coarse: number;
  fine: number; // -1 for 8-bit
}

type ShutterAction = { from: number; to: number; kind: "open" | "closed" | "strobe" | "random" };

interface WheelSlot {
  from: number;
  to: number;
  r: number;
  g: number;
  b: number;
  mode: "solid" | "split" | "scroll_cw" | "scroll_ccw";
}

interface GoboSlot {
  from: number;
  to: number;
  image: string;
}

interface RotationSlot {
  from: number;
  to: number;
  mode: "stop" | "index" | "cw" | "ccw";
}

interface PrismSlot {
  from: number;
  to: number;
  /** "" = open/none, "img:<dataURI>" = custom image, "pat:<kind>:<facets>" = procedural pattern */
  key: string;
}

export interface CellRig {
  dimmer: Slot | null;
  red: Slot | null;
  green: Slot | null;
  blue: Slot | null;
  white: Slot | null;
  amber: Slot | null;
  uv: Slot | null;
  cyan: Slot | null;
  magenta: Slot | null;
  yellow: Slot | null;
}

export interface FixtureRig {
  id: number;
  kind: FixtureKind;
  panRange: number;
  tiltRange: number;
  /** Beam angle range in degrees (equal if the fixture has no zoom). */
  beamMin: number;
  beamMax: number;
  /** Colour used when the fixture has no colour channels. */
  baseR: number;
  baseG: number;
  baseB: number;

  dimmer: Slot | null;
  red: Slot | null;
  green: Slot | null;
  blue: Slot | null;
  white: Slot | null;
  amber: Slot | null;
  uv: Slot | null;
  cyan: Slot | null;
  magenta: Slot | null;
  yellow: Slot | null;
  cto: Slot | null;
  pan: Slot | null;
  tilt: Slot | null;
  zoom: Slot | null;
  wheel: Slot | null;
  wheelSlots: WheelSlot[];
  gobo: Slot | null;
  goboSlots: GoboSlot[];
  goboRot: Slot | null;
  goboRotSlots: RotationSlot[];
  prism: Slot | null;
  prismSlots: PrismSlot[];
  prismRot: Slot | null;
  prismRotSlots: RotationSlot[];
  cells: CellRig[];
  matrixCols: number;
  matrixRows: number;
  /** Strobe / shutter channels; all must be open for light to pass. */
  shutters: { slot: Slot; actions: ShutterAction[]; type: string }[];
}

export interface FixtureSample {
  /** 0..1 after dimmer, colour mix and shutter. */
  intensity: number;
  /** Normalised beam colour (max component 1, or black). */
  r: number;
  g: number;
  b: number;
  /** Radians, 0 = DMX centre. */
  pan: number;
  tilt: number;
  /** Full beam angle in degrees. */
  beamAngle: number;
  /** Active projection texture key: "", "img:<dataURI>", or "pat:<kind>:<facets>". */
  projectionKey: string;
  /** Fixed gobo rotation angle in radians (NaN when spinning continuously). */
  goboRotIndex: number;
  /** Continuous gobo rotation speed in rad/s (signed: +CW, -CCW). */
  goboRotSpeed: number;
  /** Flat [r, g, b, intensity] per cell for multi-cell fixtures (allocation-free). */
  cellColors: Float32Array;
}

export function newSample(cellCount = 0): FixtureSample {
  return {
    intensity: 0,
    r: 1,
    g: 1,
    b: 1,
    pan: 0,
    tilt: 0,
    beamAngle: 25,
    projectionKey: "",
    goboRotIndex: 0,
    goboRotSpeed: 0,
    cellColors: new Float32Array(Math.max(0, cellCount) * 4),
  };
}

/* ------------------------------------------------------------------ build */

function slotOf(entry: PatchEntry, ch: Channel | undefined): Slot | null {
  if (!ch) return null;
  const coarse = entry.address - 1 + ch.offset;
  if (coarse < 0 || coarse >= CHANNELS_PER_UNIVERSE) return null;
  let fine = -1;
  if (ch.resolution === 2) {
    const f = entry.address - 1 + (ch.fineOffset ?? 0);
    if (f >= 0 && f < CHANNELS_PER_UNIVERSE && f !== coarse) fine = f;
  }
  return { buf: liveUniverse(entry.universe), coarse, fine };
}

function read(s: Slot): number {
  if (s.fine < 0) return s.buf[s.coarse] / 255;
  return (s.buf[s.coarse] * 256 + s.buf[s.fine]) / 65535;
}

/** Classifies a fixture from its channels and library category. */
export function fixtureKind(channels: Channel[], category = ""): FixtureKind {
  const has = (t: ChannelType) => channels.some((c) => c.type === t);
  const cat = category.toLowerCase();
  if (has(ChannelType.TypePan) || has(ChannelType.TypeTilt) || cat.includes("moving")) return "moving-head";
  const colour = channels.some((c) =>
    [
      ChannelType.TypeRed,
      ChannelType.TypeGreen,
      ChannelType.TypeBlue,
      ChannelType.TypeCyan,
      ChannelType.TypeMagenta,
      ChannelType.TypeYellow,
      ChannelType.TypeColorWheel,
    ].includes(c.type),
  );
  if (cat.includes("wash") || cat.includes("matrix") || cat.includes("pixel")) return "wash";
  if (colour || cat.includes("color") || cat.includes("colour")) return "par";
  return "dimmer";
}

const NAMED_COLOURS: [RegExp, number, number, number][] = [
  [/\b(uv|ultra ?violet|black ?light)\b/, 0.45, 0.1, 1],
  [/\b(dark |deep |congo )?blue\b/, 0.1, 0.25, 1],
  [/\b(light |pale )?blue\b|\bcyan\b|\bturquoise\b/, 0.2, 0.85, 1],
  [/\b(magenta|pink|rose)\b/, 1, 0.2, 0.75],
  [/\b(purple|violet|lavender)\b/, 0.6, 0.2, 1],
  [/\bred\b/, 1, 0.08, 0.05],
  [/\borange\b|\bamber\b/, 1, 0.5, 0.05],
  [/\byellow\b/, 1, 0.9, 0.1],
  [/\b(lime|light green)\b/, 0.6, 1, 0.15],
  [/\bgreen\b/, 0.1, 1, 0.2],
  [/\b(cto|warm|3200|2700)\b/, 1, 0.75, 0.45],
  [/\b(ctb|cool|5600|6500)\b/, 0.8, 0.9, 1],
  [/\b(white|open|no colou?r)\b/, 1, 1, 1],
];

function parseHexRGB(hex: string | undefined): [number, number, number] | null {
  if (!hex || !/^#[0-9a-fA-F]{6}$/.test(hex)) return null;
  return [
    parseInt(hex.slice(1, 3), 16) / 255,
    parseInt(hex.slice(3, 5), 16) / 255,
    parseInt(hex.slice(5, 7), 16) / 255,
  ];
}

function wheelSlots(ch: Channel | undefined): WheelSlot[] {
  const out: WheelSlot[] = [];
  for (const cap of ch?.capabilities ?? []) {
    if (cap.wheelMode === "scroll_cw" || cap.wheelMode === "scroll_ccw") {
      out.push({ from: cap.from, to: cap.to, r: 1, g: 1, b: 1, mode: cap.wheelMode });
      continue;
    }
    const rgb = parseHexRGB(cap.color);
    if (rgb) {
      if (cap.wheelMode === "split" || cap.color2) {
        const rgb2 = parseHexRGB(cap.color2);
        const r = rgb2 ? (rgb[0] + rgb2[0]) / 2 : rgb[0];
        const g = rgb2 ? (rgb[1] + rgb2[1]) / 2 : rgb[1];
        const b = rgb2 ? (rgb[2] + rgb2[2]) / 2 : rgb[2];
        out.push({ from: cap.from, to: cap.to, r, g, b, mode: "split" });
      } else {
        out.push({ from: cap.from, to: cap.to, r: rgb[0], g: rgb[1], b: rgb[2], mode: "solid" });
      }
      continue;
    }
    const d = cap.description.toLowerCase();
    if (/rainbow|scroll|rotation|spin/.test(d)) {
      const ccw = /ccw|counter|reverse/.test(d);
      out.push({ from: cap.from, to: cap.to, r: 1, g: 1, b: 1, mode: ccw ? "scroll_ccw" : "scroll_cw" });
      continue;
    }
    const hit = NAMED_COLOURS.find(([re]) => re.test(d));
    if (hit) out.push({ from: cap.from, to: cap.to, r: hit[1], g: hit[2], b: hit[3], mode: "solid" });
  }
  return out;
}

function goboSlots(ch: Channel | undefined): GoboSlot[] {
  const out: GoboSlot[] = [];
  for (const cap of ch?.capabilities ?? []) {
    if (cap.image) {
      out.push({ from: cap.from, to: cap.to, image: `img:${cap.image}` });
    }
  }
  return out;
}

function rotationSlots(ch: Channel | undefined): RotationSlot[] {
  const out: RotationSlot[] = [];
  for (const cap of ch?.capabilities ?? []) {
    let mode: RotationSlot["mode"] = "stop";
    if (
      cap.rotationMode === "stop" ||
      cap.rotationMode === "index" ||
      cap.rotationMode === "cw" ||
      cap.rotationMode === "ccw"
    ) {
      mode = cap.rotationMode;
    } else {
      const d = cap.description.toLowerCase();
      if (/ccw|counter|reverse/.test(d)) mode = "ccw";
      else if (/cw|rotat|spin/.test(d)) mode = "cw";
      else if (/index|angle|pos/.test(d)) mode = "index";
    }
    out.push({ from: cap.from, to: cap.to, mode });
  }
  return out;
}

function prismSlots(ch: Channel | undefined): PrismSlot[] {
  const out: PrismSlot[] = [];
  for (const cap of ch?.capabilities ?? []) {
    if (cap.image) {
      out.push({ from: cap.from, to: cap.to, key: `img:${cap.image}` });
      continue;
    }
    if (cap.prismKind && cap.prismKind !== "none") {
      const facets = cap.prismFacets || (cap.prismKind === "linear" ? 5 : cap.prismKind === "random" ? 8 : 3);
      out.push({ from: cap.from, to: cap.to, key: `pat:${cap.prismKind}:${facets}` });
    } else {
      out.push({ from: cap.from, to: cap.to, key: "" });
    }
  }
  return out;
}

function shutterActions(ch: Channel): ShutterAction[] {
  const out: ShutterAction[] = [];
  for (const cap of ch.capabilities ?? []) {
    if (cap.shutterKind === "open" || cap.shutterKind === "closed" || cap.shutterKind === "strobe") {
      out.push({ from: cap.from, to: cap.to, kind: cap.shutterKind });
      continue;
    }
    const d = cap.description.toLowerCase();
    const kind: ShutterAction["kind"] = /random/.test(d)
      ? "random"
      : /strob|puls|flash/.test(d)
        ? "strobe"
        : /clos|blackout|off\b/.test(d)
          ? "closed"
          : "open";
    out.push({ from: cap.from, to: cap.to, kind });
  }
  return out;
}

/** Maps the backend's fixture kind to a 3D model. */
function modelKind(kind: string | undefined, channels: Channel[], category?: string): FixtureKind {
  switch (kind) {
    case "moving-head":
    case "wash":
    case "par":
    case "dimmer":
      return kind;
    case "other":
      return "dimmer";
  }
  return fixtureKind(channels, category);
}

/** Resolves the channels of a patched fixture to live DMX slots. */
export function buildRig(entry: PatchEntry, category?: string): FixtureRig {
  const channels = entry.channels ?? [];
  const masterChannels = channels.filter((c) => !c.cell);
  const first = (t: ChannelType) => masterChannels.find((c) => c.type === t) ?? channels.find((c) => c.type === t);
  const kind = modelKind(entry.kind, channels, category);
  const wheel = first(ChannelType.TypeColorWheel);
  const gobo = first(ChannelType.TypeGobo);
  const goboRot = first(ChannelType.TypeGoboRotation);
  const prism = first(ChannelType.TypePrism);
  const prismRot = first(ChannelType.TypePrismRotation);

  const cellCount = entry.cellCount ?? channels.reduce((mx, c) => Math.max(mx, c.cell ?? 0), 0);
  const cells: CellRig[] = [];
  for (let idx = 1; idx <= cellCount; idx++) {
    const chs = channels.filter((c) => c.cell === idx);
    const cf = (t: ChannelType) => slotOf(entry, chs.find((c) => c.type === t));
    cells.push({
      dimmer: cf(ChannelType.TypeDimmer),
      red: cf(ChannelType.TypeRed),
      green: cf(ChannelType.TypeGreen),
      blue: cf(ChannelType.TypeBlue),
      white: cf(ChannelType.TypeWhite),
      amber: cf(ChannelType.TypeAmber),
      uv: cf(ChannelType.TypeUV),
      cyan: cf(ChannelType.TypeCyan),
      magenta: cf(ChannelType.TypeMagenta),
      yellow: cf(ChannelType.TypeYellow),
    });
  }
  const matrixCols = entry.matrix?.cols || Math.max(1, cells.length);
  const matrixRows = entry.matrix?.rows || 1;

  const [beamMin, beamMax] =
    kind === "moving-head" ? [8, 38] : kind === "wash" ? [12, 55] : kind === "par" ? [18, 45] : [24, 40];
  const zoom = slotOf(entry, first(ChannelType.TypeZoom));
  const fixed = kind === "moving-head" ? 16 : kind === "wash" ? 40 : kind === "par" ? 26 : 32;

  return {
    id: entry.id,
    kind,
    panRange: entry.panRange > 0 ? entry.panRange : PAN_RANGE_DEG,
    tiltRange: entry.tiltRange > 0 ? entry.tiltRange : TILT_RANGE_DEG,
    beamMin: zoom ? beamMin : fixed,
    beamMax: zoom ? beamMax : fixed,
    // Conventional dimmers: tungsten warm white.
    baseR: 1,
    baseG: kind === "dimmer" ? 0.78 : 0.95,
    baseB: kind === "dimmer" ? 0.52 : 0.88,
    dimmer: slotOf(entry, first(ChannelType.TypeDimmer)),
    red: slotOf(entry, first(ChannelType.TypeRed)),
    green: slotOf(entry, first(ChannelType.TypeGreen)),
    blue: slotOf(entry, first(ChannelType.TypeBlue)),
    white: slotOf(entry, first(ChannelType.TypeWhite)),
    amber: slotOf(entry, first(ChannelType.TypeAmber)),
    uv: slotOf(entry, first(ChannelType.TypeUV)),
    cyan: slotOf(entry, first(ChannelType.TypeCyan)),
    magenta: slotOf(entry, first(ChannelType.TypeMagenta)),
    yellow: slotOf(entry, first(ChannelType.TypeYellow)),
    cto: slotOf(entry, first(ChannelType.TypeCTO)),
    pan: slotOf(entry, first(ChannelType.TypePan)),
    tilt: slotOf(entry, first(ChannelType.TypeTilt)),
    zoom,
    wheel: slotOf(entry, wheel),
    wheelSlots: wheelSlots(wheel),
    gobo: slotOf(entry, gobo),
    goboSlots: goboSlots(gobo),
    goboRot: slotOf(entry, goboRot),
    goboRotSlots: rotationSlots(goboRot),
    prism: slotOf(entry, prism),
    prismSlots: prismSlots(prism),
    prismRot: slotOf(entry, prismRot),
    prismRotSlots: rotationSlots(prismRot),
    cells,
    matrixCols,
    matrixRows,
    shutters: channels
      .filter((c) => c.type === ChannelType.TypeStrobe || c.type === ChannelType.TypeShutter)
      .map((c) => ({ slot: slotOf(entry, c), actions: shutterActions(c), type: c.type }))
      .filter((s): s is { slot: Slot; actions: ShutterAction[]; type: ChannelType } => s.slot !== null),
  };
}

/* ----------------------------------------------------------------- sample */

/** Flash rate for a strobe range position (0..1), in Hz. */
const strobeHz = (pos: number) => 1 + 19 * pos;

/** Pseudo-random 0..1 from an integer (for random strobe). */
function hash(n: number): number {
  const x = Math.sin(n * 12.9898) * 43758.5453;
  return x - Math.floor(x);
}

function flash(time: number, hz: number, random: boolean, seed: number): number {
  if (random) {
    const tick = Math.floor(time * hz);
    return hash(tick * 31 + seed) > 0.6 && time * hz - tick < 0.25 ? 1 : 0;
  }
  return (time * hz) % 1 < 0.22 ? 1 : 0;
}

/** Shutter transmission 0..1 at `time` (seconds). */
function shutterFactor(rig: FixtureRig, time: number): number {
  let f = 1;
  for (const s of rig.shutters) {
    const v = s.slot.buf[s.slot.coarse];
    if (s.actions.length === 0) {
      // No capability info: a strobe channel is open at 0..9, strobing above.
      if (s.type === ChannelType.TypeStrobe && v >= 10) f *= flash(time, strobeHz((v - 10) / 245), false, rig.id);
      continue;
    }
    const a = s.actions.find((x) => v >= x.from && v <= x.to);
    if (!a || a.kind === "open") continue;
    if (a.kind === "closed") return 0;
    const pos = a.to > a.from ? (v - a.from) / (a.to - a.from) : 0.5;
    f *= flash(time, strobeHz(pos), a.kind === "random", rig.id);
  }
  return f;
}

/** Writes the fixture's current visual state into `out`. Allocation-free. */
export function sampleRig(rig: FixtureRig, time: number, out: FixtureSample): FixtureSample {
  if (rig.cells.length > 0) {
    const masterDim = rig.dimmer ? read(rig.dimmer) : 1;
    const shutter = rig.shutters.length > 0 ? shutterFactor(rig, time) : 1;
    const scale = masterDim * shutter;
    let sumR = 0;
    let sumG = 0;
    let sumB = 0;
    let sumI = 0;
    const buf = out.cellColors;
    for (let i = 0; i < rig.cells.length; i++) {
      const c = rig.cells[i];
      let cr = 0,
        cg = 0,
        cb = 0;
      let add = false;
      if (c.red) {
        cr += read(c.red);
        add = true;
      }
      if (c.green) {
        cg += read(c.green);
        add = true;
      }
      if (c.blue) {
        cb += read(c.blue);
        add = true;
      }
      if (c.white) {
        const w = read(c.white);
        cr += w;
        cg += w * 0.97;
        cb += w * 0.92;
        add = true;
      }
      if (c.amber) {
        const a = read(c.amber);
        cr += a;
        cg += a * 0.55;
        add = true;
      }
      if (c.uv) {
        const u = read(c.uv);
        cr += u * 0.35;
        cb += u * 0.9;
        add = true;
      }
      let ci: number;
      if (add) {
        const m = Math.max(cr, cg, cb);
        if (m > 0) {
          cr /= m;
          cg /= m;
          cb /= m;
        }
        ci = (c.dimmer ? read(c.dimmer) * Math.min(1, m) : Math.min(1, m)) * scale;
      } else {
        cr = rig.baseR;
        cg = rig.baseG;
        cb = rig.baseB;
        if (c.cyan) cr *= 1 - read(c.cyan);
        if (c.magenta) cg *= 1 - read(c.magenta);
        if (c.yellow) cb *= 1 - read(c.yellow);
        ci = (c.dimmer ? read(c.dimmer) : 1) * scale;
      }
      if (buf.length >= (i + 1) * 4) {
        buf[i * 4] = cr;
        buf[i * 4 + 1] = cg;
        buf[i * 4 + 2] = cb;
        buf[i * 4 + 3] = ci;
      }
      sumR += cr * ci;
      sumG += cg * ci;
      sumB += cb * ci;
      sumI += ci;
    }
    const avgI = sumI / rig.cells.length;
    const maxC = Math.max(sumR, sumG, sumB);
    out.intensity = avgI;
    out.r = maxC > 0 ? sumR / maxC : 1;
    out.g = maxC > 0 ? sumG / maxC : 1;
    out.b = maxC > 0 ? sumB / maxC : 1;
    out.pan = rig.pan ? (read(rig.pan) - 0.5) * rig.panRange * DEG : 0;
    out.tilt = rig.tilt ? (read(rig.tilt) - 0.5) * rig.tiltRange * DEG : 0;
    out.beamAngle = rig.zoom ? rig.beamMin + (rig.beamMax - rig.beamMin) * read(rig.zoom) : rig.beamMin;
    out.projectionKey = "";
    out.goboRotIndex = 0;
    out.goboRotSpeed = 0;
    return out;
  }

  // Additive mix.
  let r = 0;
  let g = 0;
  let b = 0;
  let additive = false;
  if (rig.red) {
    r += read(rig.red);
    additive = true;
  }
  if (rig.green) {
    g += read(rig.green);
    additive = true;
  }
  if (rig.blue) {
    b += read(rig.blue);
    additive = true;
  }
  if (rig.white) {
    const w = read(rig.white);
    r += w;
    g += w * 0.97;
    b += w * 0.92;
    additive = true;
  }
  if (rig.amber) {
    const a = read(rig.amber);
    r += a;
    g += a * 0.55;
    additive = true;
  }
  if (rig.uv) {
    const u = read(rig.uv);
    r += u * 0.35;
    b += u * 0.9;
    additive = true;
  }

  let level: number;
  if (additive) {
    const m = Math.max(r, g, b);
    if (m > 0) {
      r /= m;
      g /= m;
      b /= m;
    }
    // Without a dimmer the colour channels are the intensity.
    level = rig.dimmer ? read(rig.dimmer) * Math.min(1, m) : Math.min(1, m);
  } else {
    r = rig.baseR;
    g = rig.baseG;
    b = rig.baseB;
    // Fixtures without dimmer or colour mix (e.g. pure CMY): treat as open.
    level = rig.dimmer ? read(rig.dimmer) : 1;
  }

  // Subtractive filters: CMY flags, CTO, colour wheel.
  if (rig.cyan) r *= 1 - read(rig.cyan);
  if (rig.magenta) g *= 1 - read(rig.magenta);
  if (rig.yellow) b *= 1 - read(rig.yellow);
  if (rig.cto) {
    const c = read(rig.cto);
    g *= 1 - c * 0.25;
    b *= 1 - c * 0.55;
  }
  if (rig.wheel && rig.wheelSlots.length > 0) {
    const v = rig.wheel.buf[rig.wheel.coarse];
    for (const s of rig.wheelSlots) {
      if (v < s.from || v > s.to) continue;
      if (s.mode === "scroll_cw" || s.mode === "scroll_ccw") {
        const speedNorm = s.to > s.from ? (v - s.from) / (s.to - s.from) : 0.5;
        const dir = s.mode === "scroll_ccw" ? -1 : 1;
        const h = (dir * time * (0.15 + 1.85 * speedNorm)) % 1;
        r *= 0.5 + 0.5 * Math.cos(2 * Math.PI * h);
        g *= 0.5 + 0.5 * Math.cos(2 * Math.PI * (h - 1 / 3));
        b *= 0.5 + 0.5 * Math.cos(2 * Math.PI * (h - 2 / 3));
      } else {
        r *= s.r;
        g *= s.g;
        b *= s.b;
      }
      break;
    }
  }
  const m = Math.max(r, g, b);
  if (m > 0) {
    // Filters darken the beam: keep hue normalised, move loss into intensity.
    level *= m;
    r /= m;
    g /= m;
    b /= m;
  }

  out.intensity = rig.shutters.length > 0 && level > 0 ? level * shutterFactor(rig, time) : level;
  out.r = r;
  out.g = g;
  out.b = b;
  out.pan = rig.pan ? (read(rig.pan) - 0.5) * rig.panRange * DEG : 0;
  out.tilt = rig.tilt ? (read(rig.tilt) - 0.5) * rig.tiltRange * DEG : 0;
  out.beamAngle = rig.zoom ? rig.beamMin + (rig.beamMax - rig.beamMin) * read(rig.zoom) : rig.beamMin;

  let proj = "";
  let projFromPrism = false;
  if (rig.prism && rig.prismSlots.length > 0) {
    const pv = rig.prism.buf[rig.prism.coarse];
    for (const ps of rig.prismSlots) {
      if (pv >= ps.from && pv <= ps.to) {
        proj = ps.key;
        projFromPrism = proj !== "";
        break;
      }
    }
  }
  if (!proj && rig.gobo && rig.goboSlots.length > 0) {
    const gv = rig.gobo.buf[rig.gobo.coarse];
    for (const gs of rig.goboSlots) {
      if (gv >= gs.from && gv <= gs.to) {
        proj = gs.image;
        break;
      }
    }
  }
  out.projectionKey = proj;

  out.goboRotIndex = 0;
  out.goboRotSpeed = 0;
  const rotSlot = projFromPrism ? rig.prismRot : rig.goboRot;
  const rotCaps = projFromPrism ? rig.prismRotSlots : rig.goboRotSlots;
  if (rotSlot && rotCaps.length > 0) {
    const rv = rotSlot.buf[rotSlot.coarse];
    for (const rs of rotCaps) {
      if (rv < rs.from || rv > rs.to) continue;
      const frac = rs.to > rs.from ? (rv - rs.from) / (rs.to - rs.from) : 0.5;
      if (rs.mode === "index") {
        out.goboRotIndex = frac * Math.PI * 2;
      } else if (rs.mode === "cw") {
        out.goboRotIndex = Number.NaN;
        out.goboRotSpeed = 0.4 + frac * 5.0;
      } else if (rs.mode === "ccw") {
        out.goboRotIndex = Number.NaN;
        out.goboRotSpeed = -(0.4 + frac * 5.0);
      }
      break;
    }
  }
  return out;
}
