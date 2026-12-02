// Small building blocks shared by the side panels and toolbars of the stage
// views (2D plot and 3D visualizer).
import * as React from "react";
import { Input } from "@/components/ui/input";
import { tidy } from "@/lib/stage";
import { cn } from "@/lib/utils";

/** Toolbar toggle button (amber when on). */
export function Toggle({ on, children, ...props }: { on: boolean } & React.ComponentProps<"button">) {
  return (
    <button
      {...props}
      className={cn(
        "flex h-7 cursor-pointer items-center gap-1.5 rounded-md px-2.5 text-[11px] font-semibold uppercase tracking-wide transition-colors disabled:cursor-not-allowed disabled:opacity-40 [&_svg]:size-3.5",
        on ? "bg-primary/15 text-primary" : "text-muted-foreground hover:bg-accent hover:text-foreground",
      )}
    >
      {children}
    </button>
  );
}

/** Titled group in an inspector panel. */
export function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div>
      <div className="mb-1.5 text-[10px] font-bold uppercase tracking-widest text-muted-foreground">{title}</div>
      {children}
    </div>
  );
}

/**
 * Numeric input that commits on blur / Enter (Escape reverts). An undefined
 * value shows "mixed" for multi-selections.
 */
export function NumberField({
  label,
  value,
  step,
  min,
  max,
  disabled,
  onCommit,
}: {
  label: string;
  value: number | undefined;
  step: number;
  min?: number;
  max?: number;
  disabled?: boolean;
  onCommit: (v: number) => void;
}) {
  const shown = value === undefined ? "" : String(tidy(value));
  const [text, setText] = React.useState(shown);
  React.useEffect(() => setText(shown), [shown]);
  const commit = () => {
    const v = Number(text.replace(",", "."));
    if (text.trim() === "" || !Number.isFinite(v)) return setText(shown);
    const clamped = Math.min(max ?? Infinity, Math.max(min ?? -Infinity, v));
    if (clamped !== v) setText(String(tidy(clamped)));
    if (clamped !== value) onCommit(clamped);
  };
  return (
    <label className="flex flex-col gap-0.5">
      <span className="text-[9px] uppercase tracking-wider text-muted-foreground">{label}</span>
      <Input
        type="number"
        step={step}
        min={min}
        max={max}
        value={text}
        placeholder="mixed"
        disabled={disabled}
        className="h-7 px-1.5 text-[12px]"
        onChange={(e) => setText(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === "Enter") (e.target as HTMLInputElement).blur();
          if (e.key === "Escape") {
            setText(shown);
            (e.target as HTMLInputElement).blur();
          }
        }}
      />
    </label>
  );
}
