import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

/** DMX byte → percentage string, console style ("FL" for full). */
export function formatPercent(v01: number): string {
  const p = Math.round(v01 * 100);
  return p >= 100 ? "FL" : p.toString().padStart(2, "0");
}

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message || err.name || "Unknown error";
  if (typeof err === "string") return err || "Unknown error";
  try {
    const s = JSON.stringify(err);
    return s && s !== "{}" ? s : String(err);
  } catch {
    return String(err);
  }
}
