import { ChannelType } from "@/lib/api";

/** Stable, distinguishable hue per fixture ID (golden-angle spacing). */
export function fixtureHue(id: number): number {
  return Math.round((id * 137.508) % 360);
}

export function fixtureColor(id: number, alpha = 1): string {
  return `hsl(${fixtureHue(id)} 70% 55% / ${alpha})`;
}

/** Fader accent colour per channel type. */
export function channelTypeColor(t: ChannelType | string): string {
  switch (t) {
    case ChannelType.TypeRed:
      return "#ff4d4f";
    case ChannelType.TypeGreen:
      return "#3ddc84";
    case ChannelType.TypeBlue:
      return "#3a7bff";
    case ChannelType.TypeWhite:
      return "#f4f5f7";
    case ChannelType.TypeAmber:
      return "#ffa31a";
    case ChannelType.TypeUV:
      return "#a259ff";
    case ChannelType.TypeCyan:
      return "#22d3ee";
    case ChannelType.TypeMagenta:
      return "#f0abfc";
    case ChannelType.TypeYellow:
      return "#fde047";
    case ChannelType.TypeDimmer:
      return "#ffb020";
    case ChannelType.TypePan:
    case ChannelType.TypeTilt:
    case ChannelType.TypeSpeed:
      return "#3ab8ff";
    default:
      return "#9aa4b2";
  }
}

/** Short label for a channel type, as printed on console fader strips. */
export function channelTypeShort(t: ChannelType | string): string {
  const map: Record<string, string> = {
    Dimmer: "DIM",
    Red: "R",
    Green: "G",
    Blue: "B",
    White: "W",
    Amber: "A",
    UV: "UV",
    Pan: "PAN",
    Tilt: "TILT",
    Speed: "SPD",
    Strobe: "STRB",
    Shutter: "SHUT",
    ColorWheel: "CLR",
    Gobo: "GOBO",
    GoboRotation: "GROT",
    Focus: "FOC",
    Zoom: "ZOOM",
    Iris: "IRIS",
    Prism: "PRSM",
    PrismRotation: "PROT",
    Frost: "FRST",
    CTO: "CTO",
    Effect: "FX",
    Control: "CTRL",
  };
  return map[t] ?? "—";
}

/** Approximate colour of a white at `kelvin` (Tanner Helland), as #rrggbb. Mirrors CCTToRGB in Go. */
export function cctToHex(kelvin: number): string {
  const t = Math.max(1000, Math.min(40000, kelvin)) / 100;
  let r: number;
  let g: number;
  let b: number;
  if (t <= 66) {
    r = 255;
    g = 99.4708025861 * Math.log(t) - 161.1195681661;
  } else {
    r = 329.698727446 * Math.pow(t - 60, -0.1332047592);
    g = 288.1221695283 * Math.pow(t - 60, -0.0755148492);
  }
  if (t >= 66) b = 255;
  else if (t <= 19) b = 0;
  else b = 138.5177312231 * Math.log(t - 10) - 305.0447927307;
  const c = [r, g, b].map((v) => Math.max(0, Math.min(255, v)));
  const m = Math.max(...c) || 1;
  return (
    "#" +
    c
      .map((v) =>
        Math.round((v / m) * 255)
          .toString(16)
          .padStart(2, "0"),
      )
      .join("")
  );
}

/** Hue (0..360) of a group tile: its own colour or a stable automatic one. */
export function groupColor(id: number, color?: string): string {
  return color || `hsl(${(id * 67 + 200) % 360} 65% 55%)`;
}

/** Colour swatches offered by the programmer (typical gel-like colours). */
export const SWATCHES = [
  "#ffffff",
  "#ffd9a8",
  "#ff0000",
  "#ff4000",
  "#ff8000",
  "#ffc000",
  "#ffff00",
  "#80ff00",
  "#00ff00",
  "#00ff80",
  "#00ffff",
  "#0080ff",
  "#0000ff",
  "#4000ff",
  "#8000ff",
  "#ff00ff",
  "#ff0080",
  "#ff6080",
];
