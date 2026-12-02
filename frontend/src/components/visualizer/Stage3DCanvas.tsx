import * as React from "react";
import * as THREE from "three";
import { Canvas, useFrame } from "@react-three/fiber";
import { OrbitControls, TransformControls } from "@react-three/drei";
import type { TransformControls as TransformControlsImpl } from "three-stdlib";
import type { PatchEntry } from "@/lib/api";
import { buildRig, type FixtureRig } from "@/lib/visualizer";
import { useConsole } from "@/store/console";
import { useProgrammer } from "@/store/programmer";
import { saveTransforms, transformOf, useVisualizer, type Transform } from "@/store/visualizer";
import type { POI } from "@/lib/api";
import { CameraRig } from "./CameraRig";
import { Fixture3D } from "./Fixture3D";
import { AimMarker, POIMarkers } from "./POIMarkers";
import { StageEnvironment } from "./StageEnvironment";
import { DEG, FALLBACK_STAGE, MAX_SPOTLIGHTS } from "./scene";

const MOVE_SNAP = 0.05; // metres
const round = (v: number) => Math.round(v * 1000) / 1000;
const ROTATE_SNAP = 15 * DEG;

/**
 * The 3D stage. Default export so views can load it lazily: three.js and
 * React Three Fiber stay out of the main bundle until the visualizer opens.
 */
export default function Stage3DCanvas() {
  const aimMode = useVisualizer((s) => s.aimMode);
  const fpsTextRef = React.useRef<HTMLSpanElement>(null);
  const fpsDotRef = React.useRef<HTMLSpanElement>(null);

  return (
    <div className="relative h-full w-full">
      <Canvas
        style={aimMode ? { cursor: "crosshair" } : undefined}
        dpr={[1, 2]}
        camera={{ fov: 45, near: 0.05, far: 400, position: [8, 8, 14] }}
        gl={{ antialias: true, powerPreference: "high-performance" }}
        onPointerMissed={onPointerMissed}
        className="!absolute inset-0"
      >
        <FpsMeter textRef={fpsTextRef} dotRef={fpsDotRef} />
        <Scene />
      </Canvas>
      <div className="pointer-events-none absolute bottom-2 left-2 z-20 flex items-center gap-1.5 rounded-sm border border-border/80 bg-background/80 px-2 py-0.5 font-mono text-[10px] text-muted-foreground backdrop-blur-xs">
        <span ref={fpsDotRef} className="size-1.5 rounded-full bg-success" />
        <span ref={fpsTextRef}>— FPS</span>
      </div>
    </div>
  );
}

/** Measures real WebGL render FPS inside useFrame and updates the overlay DOM directly (0 React re-renders). */
function FpsMeter({
  textRef,
  dotRef,
}: {
  textRef: React.RefObject<HTMLSpanElement | null>;
  dotRef: React.RefObject<HTMLSpanElement | null>;
}) {
  const acc = React.useRef({ frames: 0, last: performance.now() });
  useFrame(() => {
    const a = acc.current;
    a.frames++;
    const now = performance.now();
    const dt = now - a.last;
    if (dt >= 400) {
      const fps = Math.round((a.frames * 1000) / dt);
      const ms = (dt / a.frames).toFixed(1);
      if (textRef.current) textRef.current.textContent = `${fps} FPS · ${ms} ms`;
      if (dotRef.current) {
        dotRef.current.className =
          "size-1.5 rounded-full " + (fps >= 50 ? "bg-success" : fps >= 30 ? "bg-warning" : "bg-destructive");
      }
      a.frames = 0;
      a.last = now;
    }
  });
  return null;
}

/** The mounted TransformControls, if any: clicks on its handles must not deselect. */
let gizmo: GizmoState | null = null;

/** Runtime fields of three-stdlib's TransformControls (private in its typings). */
interface GizmoState {
  axis: string | null;
  dragging: boolean;
}

function onPointerMissed(e: MouseEvent) {
  if (gizmo?.axis || gizmo?.dragging || e.button !== 0 || e.shiftKey || e.ctrlKey || e.metaKey) return;
  useConsole.getState().select([]);
}

function Scene() {
  const patch = useConsole((s) => s.patch);
  const definitions = useConsole((s) => s.definitions);
  const selected = useConsole((s) => s.selected);
  const stage = useConsole((s) => s.stage) ?? FALLBACK_STAGE;
  const labels = useVisualizer((s) => s.labels);
  const aimMode = useVisualizer((s) => s.aimMode);
  const showPOIs = useVisualizer((s) => s.showPOIs);
  const [aimPoint, setAimPoint] = React.useState<THREE.Vector3 | null>(null);

  React.useEffect(() => {
    if (!aimPoint) return;
    const t = setTimeout(() => setAimPoint(null), 1500);
    return () => clearTimeout(t);
  }, [aimPoint]);

  const needSelection = () => {
    if (useConsole.getState().selected.length > 0) return true;
    useConsole.getState().notify("Select moving heads first, then click where they should point");
    return false;
  };
  const onSurfaceClick = React.useCallback((p: THREE.Vector3) => {
    if (!needSelection()) return;
    setAimPoint(p);
    void useProgrammer.getState().aimAt({ x: round(p.x), y: round(p.y), z: round(p.z) });
  }, []);
  const onPOI = React.useCallback((poi: POI) => {
    if (!needSelection()) return;
    setAimPoint(new THREE.Vector3(poi.position.x, poi.position.y, poi.position.z));
    void useProgrammer.getState().aimAtPOI(poi.id);
  }, []);

  // Rigs only change with the patch; DMX is read live from the buffers.
  const rigs = React.useMemo(() => {
    const category = new Map(definitions.map((d) => [d.id, d.category]));
    const out = new Map<number, FixtureRig>();
    for (const p of patch) if (!p.missing) out.set(p.id, buildRig(p, category.get(p.definitionId)));
    return out;
  }, [patch, definitions]);

  // A stable set of real spot lights (changing it recompiles every shader).
  const lit = React.useMemo(
    () =>
      new Set(
        [...patch]
          .filter((p) => rigs.has(p.id))
          .sort((a, b) => a.id - b.id)
          .slice(0, MAX_SPOTLIGHTS)
          .map((p) => p.id),
      ),
    [patch, rigs],
  );

  const objects = React.useRef(new Map<number, THREE.Object3D>());
  const [registry, bump] = React.useReducer((n: number) => n + 1, 0);
  const register = React.useCallback((id: number, obj: THREE.Object3D | null) => {
    if (obj) objects.current.set(id, obj);
    else objects.current.delete(id);
    bump();
  }, []);

  const onSelect = React.useCallback((id: number, additive: boolean) => {
    useConsole.getState().toggleSelect(id, additive);
  }, []);

  const selectedSet = React.useMemo(() => new Set(selected), [selected]);

  return (
    <>
      <StageEnvironment stage={stage} onSurfaceClick={aimMode ? onSurfaceClick : undefined} />
      {showPOIs && <POIMarkers pois={stage.pois ?? []} onPick={onPOI} />}
      <AimMarker point={aimPoint} />
      {patch.map((p) => {
        const rig = rigs.get(p.id);
        if (!rig) return null;
        return (
          <Fixture3D
            key={p.id}
            entry={p}
            rig={rig}
            selected={selectedSet.has(p.id)}
            castLight={lit.has(p.id)}
            showLabel={labels}
            register={register}
            onSelect={onSelect}
          />
        );
      })}
      <OrbitControls
        makeDefault
        enableDamping
        dampingFactor={0.12}
        maxPolarAngle={Math.PI * 0.495}
        minDistance={1}
        maxDistance={120}
      />
      <CameraRig />
      <RigGizmo objects={objects.current} registry={registry} patch={patch} selected={selected} />
    </>
  );
}

const close = (a: number, b: number, eps: number) => Math.abs(a - b) < eps;

function sameTransform(a: Transform, b: Transform) {
  const pos = (["x", "y", "z"] as const).every((k) => close(a.position[k], b.position[k], 0.0005));
  // Compare rotations modulo 360°.
  const rot = (["x", "y", "z"] as const).every((k) => {
    const d = ((((a.rotation[k] - b.rotation[k]) % 360) + 540) % 360) - 180;
    return Math.abs(d) < 0.001;
  });
  return pos && rot;
}

/** TransformControls on the (single) selected fixture while "Edit Rig" is on. */
function RigGizmo({
  objects,
  registry,
  patch,
  selected,
}: {
  objects: Map<number, THREE.Object3D>;
  registry: number;
  patch: PatchEntry[];
  selected: number[];
}) {
  const editing = useVisualizer((s) => s.editing);
  const mode = useVisualizer((s) => s.transformMode);
  const snap = useVisualizer((s) => s.snap);
  const controls = React.useRef<TransformControlsImpl>(null);

  const id = selected.length === 1 ? selected[0] : null;
  const object = React.useMemo(
    () => (editing && id !== null ? (objects.get(id) ?? null) : null),
    // `registry` changes whenever a fixture object (re)mounts.
    [editing, id, objects, registry],
  );

  React.useEffect(() => {
    gizmo = controls.current as unknown as GizmoState | null;
    return () => {
      gizmo = null;
    };
  }, [object]);

  if (!object || id === null) return null;

  const commit = () => {
    const entry = patch.find((p) => p.id === id);
    if (!entry) return;
    const before = transformOf(entry);
    const { position: p, rotation: r } = object;
    const after = {
      ...before,
      position: { x: p.x, y: p.y, z: p.z },
      rotation: { x: r.x / DEG, y: r.y / DEG, z: r.z / DEG },
    };
    if (sameTransform(before, after)) return; // clicked the gizmo without dragging
    void saveTransforms([{ id, transform: after }]).then((ok) => {
      if (ok) return;
      // Backend refused: put the object back where the show says it is.
      object.position.set(before.position.x, before.position.y, before.position.z);
      object.rotation.set(before.rotation.x * DEG, before.rotation.y * DEG, before.rotation.z * DEG, "XYZ");
    });
  };

  return (
    <TransformControls
      ref={controls}
      object={object}
      mode={mode}
      size={0.75}
      translationSnap={snap ? MOVE_SNAP : null}
      rotationSnap={snap ? ROTATE_SNAP : null}
      onMouseUp={commit}
    />
  );
}
