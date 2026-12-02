import * as React from "react";
import * as THREE from "three";
import { useFrame, type ThreeEvent } from "@react-three/fiber";
import { Html } from "@react-three/drei";
import { prismFacetPositions } from "@/components/CapabilityIcons";
import type { PatchEntry } from "@/lib/api";
import { HEAD_PIVOT, newSample, sampleRig, type FixtureRig } from "@/lib/visualizer";
import { useConsole } from "@/store/console";
import { ACCENT, BEAM_LENGTH, DEG, GEO, PODIUM_HEIGHT, FALLBACK_STAGE } from "./scene";
import { createBeamGeometry, createBeamMaterial } from "./beamMaterial";

const beamGeometry = createBeamGeometry();
const noRaycast = () => null;

/** Below this intensity the beam, lens glow and light are switched off. */
const OFF = 0.003;
/** Pan/tilt follow DMX with a short exponential lag (smooths 30 Hz frames). */
const MOTION_RESPONSE = 14;

interface Props {
  entry: PatchEntry;
  rig: FixtureRig;
  selected: boolean;
  castLight: boolean;
  showLabel: boolean;
  register: (id: number, obj: THREE.Object3D | null) => void;
  onSelect: (id: number, additive: boolean) => void;
}

/**
 * One patched fixture. React renders it only when its patch entry, rig or
 * selection changes; all live DMX state (intensity, colour, pan/tilt, strobe,
 * zoom) is applied by mutating three.js objects inside useFrame.
 */
export const Fixture3D = React.memo(function Fixture3D({
  entry,
  rig,
  selected,
  castLight,
  showLabel,
  register,
  onSelect,
}: Props) {
  const yoke = React.useRef<THREE.Group>(null);
  const head = React.useRef<THREE.Group>(null);
  const cone = React.useRef<THREE.Mesh>(null);
  const light = React.useRef<THREE.SpotLight>(null);
  const target = React.useRef<THREE.Object3D>(null);

  const lensMat = React.useMemo(
    () => new THREE.MeshStandardMaterial({ color: "#0a0a0a", roughness: 0.25, metalness: 0.1, toneMapped: false }),
    [],
  );
  const housing = React.useMemo(
    () => new THREE.MeshStandardMaterial({ color: "#1b1e23", roughness: 0.55, metalness: 0.4 }),
    [],
  );
  const beamMat = React.useMemo(createBeamMaterial, []);
  const sample = React.useMemo(() => newSample(rig.cells.length), [rig.cells.length]);
  const cellMats = React.useMemo(
    () =>
      rig.cells.length > 1
        ? rig.cells.map(
            () =>
              new THREE.MeshStandardMaterial({
                color: "#0a0a0a",
                roughness: 0.25,
                metalness: 0.1,
                toneMapped: false,
              }),
          )
        : [],
    [rig.cells.length],
  );
  const motion = React.useRef({ pan: 0, tilt: 0, init: false });
  const goboTextures = React.useRef<Map<string, THREE.Texture>>(new Map());
  const lastProj = React.useRef<string>("");
  const rotAngle = React.useRef<number>(0);

  React.useEffect(
    () => () => {
      lensMat.dispose();
      beamMat.dispose();
      housing.dispose();
      cellMats.forEach((m) => m.dispose());
      goboTextures.current.forEach((tex) => tex.dispose());
      goboTextures.current.clear();
    },
    [lensMat, beamMat, housing, cellMats],
  );

  React.useEffect(() => {
    housing.emissive.set(selected ? ACCENT : "#000000");
    housing.emissiveIntensity = selected ? 0.18 : 0;
  }, [housing, selected]);

  React.useLayoutEffect(() => {
    if (light.current && target.current) light.current.target = target.current;
  }, [castLight]);

  const setRoot = React.useCallback((o: THREE.Group | null) => register(entry.id, o), [register, entry.id]);

  useFrame((state, delta) => {
    const s = sampleRig(rig, state.clock.elapsedTime, sample);
    const st = useConsole.getState().stage ?? FALLBACK_STAGE;

    if (rig.kind === "moving-head") {
      const m = motion.current;
      if (!m.init) {
        m.pan = s.pan;
        m.tilt = s.tilt;
        m.init = true;
      } else {
        const k = 1 - Math.exp(-delta * MOTION_RESPONSE);
        m.pan += (s.pan - m.pan) * k;
        m.tilt += (s.tilt - m.tilt) * k;
      }
      if (yoke.current) yoke.current.rotation.y = m.pan;
      if (head.current) head.current.rotation.x = m.tilt;
    }

    const on = s.intensity > OFF;
    const I = on ? s.intensity : 0;
    // Lens glow: emissive colour above 1 reads as "hot" with tone mapping off.
    lensMat.emissive.setRGB(s.r * I * 2.2, s.g * I * 2.2, s.b * I * 2.2);
    if (cellMats.length > 0) {
      const buf = s.cellColors;
      for (let i = 0; i < cellMats.length; i++) {
        const ci = buf[i * 4 + 3] > OFF ? buf[i * 4 + 3] : 0;
        cellMats[i].emissive.setRGB(buf[i * 4] * ci * 2.4, buf[i * 4 + 1] * ci * 2.4, buf[i * 4 + 2] * ci * 2.4);
      }
    }

    const c = cone.current;
    if (c) {
      c.visible = on && st.haze > 0;
      if (c.visible) {
        const radius = BEAM_LENGTH * Math.tan((s.beamAngle / 2) * DEG);
        c.scale.set(radius, BEAM_LENGTH, radius);
        const u = beamMat.uniforms;
        u.uColor.value.setRGB(s.r, s.g, s.b);
        u.uIntensity.value = I;
        u.uHaze.value = st.haze;
        u.uDeck.value.set(-st.width / 2, st.width / 2, -st.depth, 0);
        u.uHouseFloor.value = -PODIUM_HEIGHT;
        u.uCycHeight.value = st.height;
        c.getWorldPosition(u.uOrigin.value);
      }
    }

    const l = light.current;
    if (l) {
      l.visible = on;
      l.intensity = I * 90;
      l.color.setRGB(s.r, s.g, s.b);
      l.angle = Math.min(Math.PI / 2.2, (s.beamAngle / 2) * DEG * 1.1);
      if (s.projectionKey !== lastProj.current) {
        lastProj.current = s.projectionKey;
        if (!s.projectionKey) {
          l.map = null;
        } else {
          let tex = goboTextures.current.get(s.projectionKey);
          if (!tex) {
            tex = createProjectionTexture(s.projectionKey);
            goboTextures.current.set(s.projectionKey, tex);
          }
          l.map = tex;
        }
      }
      if (l.map) {
        if (Number.isNaN(s.goboRotIndex)) {
          rotAngle.current = (rotAngle.current + s.goboRotSpeed * delta) % (Math.PI * 2);
        } else {
          rotAngle.current = s.goboRotIndex;
        }
        l.map.rotation = rotAngle.current;
      }
    }
  });

  const beam = (
    <>
      <mesh ref={cone} geometry={beamGeometry} material={beamMat} raycast={noRaycast} renderOrder={10} />
      {castLight && (
        <spotLight ref={light} penumbra={0.55} decay={1.6} distance={BEAM_LENGTH} intensity={0}>
          <object3D ref={target} position={[0, 1, 0]} />
        </spotLight>
      )}
    </>
  );

  const labelOffset = React.useMemo(() => {
    // Local offset that points to world-up, so labels float above the fixture
    // whichever way it is mounted.
    const r = entry.rotation;
    const q = new THREE.Quaternion().setFromEuler(new THREE.Euler(r.x * DEG, r.y * DEG, r.z * DEG, "XYZ"));
    const standing = new THREE.Vector3(0, 1, 0).applyQuaternion(q).y > 0;
    return new THREE.Vector3(0, standing ? 0.75 : 0.55, 0).applyQuaternion(q.invert()).toArray();
  }, [entry.rotation]);

  return (
    <group
      ref={setRoot}
      position={[entry.position.x, entry.position.y, entry.position.z]}
      rotation={[entry.rotation.x * DEG, entry.rotation.y * DEG, entry.rotation.z * DEG]}
      onClick={(e: ThreeEvent<MouseEvent>) => {
        e.stopPropagation();
        onSelect(entry.id, e.nativeEvent.shiftKey || e.nativeEvent.ctrlKey || e.nativeEvent.metaKey);
      }}
      onPointerOver={(e) => {
        e.stopPropagation();
        document.body.style.cursor = "pointer";
      }}
      onPointerOut={() => {
        document.body.style.cursor = "";
      }}
    >
      {rig.kind === "moving-head" ? (
        <>
          <mesh geometry={GEO.mhBase} material={housing} position={[0, 0.06, 0]} />
          <group ref={yoke} position={[0, 0.12, 0]}>
            <mesh geometry={GEO.mhYokePlate} material={housing} position={[0, 0.02, 0]} />
            <mesh geometry={GEO.mhYokeArm} material={housing} position={[-0.17, 0.17, 0]} />
            <mesh geometry={GEO.mhYokeArm} material={housing} position={[0.17, 0.17, 0]} />
            {/* Tilt axis at HEAD_PIVOT (0.12 base + 0.26) above the mount. */}
            <group ref={head} position={[0, HEAD_PIVOT - 0.12, 0]}>
              <mesh geometry={GEO.mhHead} material={housing} position={[0, 0.05, 0]} />
              <mesh geometry={GEO.lens} material={lensMat} position={[0, 0.221, 0]} scale={0.1} />
              <group position={[0, 0.222, 0]}>{beam}</group>
            </group>
          </group>
        </>
      ) : rig.cells.length > 1 ? (
        <MatrixModel
          cols={rig.matrixCols}
          rows={rig.matrixRows}
          housing={housing}
          cellMats={cellMats}
          beam={beam}
        />
      ) : (
        <ParModel kind={rig.kind} housing={housing} lensMat={lensMat} beam={beam} />
      )}

      {selected && <mesh geometry={GEO.selectRing} raycast={noRaycast} material={selectRingMaterial} />}
      {(showLabel || selected) && (
        <Html position={labelOffset} center zIndexRange={[20, 0]} style={{ pointerEvents: "none" }}>
          <div
            className={
              "whitespace-nowrap rounded-sm border px-1 font-mono text-[10px] leading-4 " +
              (selected
                ? "border-primary bg-primary/20 text-primary"
                : "border-border bg-background/70 text-muted-foreground")
            }
          >
            {entry.id}
            {selected && <span className="ml-1 font-sans">{entry.name}</span>}
          </div>
        </Html>
      )}
    </group>
  );
});

const selectRingMaterial = new THREE.MeshBasicMaterial({ color: ACCENT, toneMapped: false });

/** Builds a SpotLight projection texture from either an uploaded data URI or a procedural prism pattern. */
function createProjectionTexture(key: string): THREE.Texture {
  if (key.startsWith("img:")) {
    const tex = new THREE.TextureLoader().load(key.slice(4));
    tex.colorSpace = THREE.SRGBColorSpace;
    tex.center.set(0.5, 0.5);
    return tex;
  }
  const [, kind, facetsStr] = key.split(":");
  const facets = Number(facetsStr) || 3;
  const size = 128;
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext("2d");
  if (ctx) {
    ctx.fillStyle = "#000000";
    ctx.fillRect(0, 0, size, size);
    const pts = prismFacetPositions(kind, facets);
    const radius = facets > 12 ? 8 : facets > 6 ? 11 : 15;
    for (const [nx, ny] of pts) {
      const cx = size / 2 + nx * (size * 0.42);
      const cy = size / 2 + ny * (size * 0.42);
      const grad = ctx.createRadialGradient(cx, cy, radius * 0.2, cx, cy, radius);
      grad.addColorStop(0, "rgba(255,255,255,1)");
      grad.addColorStop(0.75, "rgba(255,255,255,0.85)");
      grad.addColorStop(1, "rgba(255,255,255,0)");
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.arc(cx, cy, radius, 0, Math.PI * 2);
      ctx.fill();
    }
  }
  const tex = new THREE.CanvasTexture(canvas);
  tex.colorSpace = THREE.SRGBColorSpace;
  tex.center.set(0.5, 0.5);
  return tex;
}

/** Multi-cell LED bar / pixel matrix: renders N individual glowing lenses in a cols×rows grid. */
function MatrixModel({
  cols,
  rows,
  housing,
  cellMats,
  beam,
}: {
  cols: number;
  rows: number;
  housing: THREE.Material;
  cellMats: THREE.Material[];
  beam: React.ReactNode;
}) {
  const c = Math.max(1, cols);
  const r = Math.max(1, rows);
  const cellStep = c > 6 || r > 6 ? 0.11 : 0.16;
  const width = Math.max(0.28, c * cellStep + 0.08);
  const depth = Math.max(0.18, r * cellStep + 0.08);
  const height = 0.16;
  const lensR = Math.min(0.065, cellStep * 0.42);
  const pivot = 0.2;
  const front = pivot + height / 2;

  return (
    <>
      <mesh geometry={GEO.clamp} material={housing} position={[0, 0.04, 0]} />
      <mesh material={housing} position={[0, pivot, 0]}>
        <boxGeometry args={[width, height, depth]} />
      </mesh>
      {cellMats.map((mat, idx) => {
        const col = idx % c;
        const row = Math.floor(idx / c);
        const x = (col - (c - 1) / 2) * cellStep;
        const z = (row - (r - 1) / 2) * cellStep;
        return (
          <mesh
            key={idx}
            geometry={GEO.lens}
            material={mat}
            position={[x, front + 0.002, z]}
            scale={lensR}
          />
        );
      })}
      <group position={[0, front + 0.004, 0]}>{beam}</group>
    </>
  );
}

/** PAR can / wash / conventional: bracket at the origin, beam along +Y. */
function ParModel({
  kind,
  housing,
  lensMat,
  beam,
}: {
  kind: FixtureRig["kind"];
  housing: THREE.Material;
  lensMat: THREE.Material;
  beam: React.ReactNode;
}) {
  const body = kind === "wash" ? GEO.washBody : kind === "dimmer" ? GEO.dimmerBody : GEO.parBody;
  const length = kind === "wash" ? 0.26 : kind === "dimmer" ? 0.4 : 0.3;
  const lensR = kind === "wash" ? 0.135 : kind === "dimmer" ? 0.08 : 0.095;
  const pivot = 0.24; // body centre above the clamp
  const front = pivot + length / 2;
  return (
    <>
      <mesh geometry={GEO.clamp} material={housing} position={[0, 0.04, 0]} />
      <mesh geometry={GEO.bracketBar} material={housing} position={[0, 0.08, 0]} />
      <mesh geometry={GEO.bracketArm} material={housing} position={[-0.15, 0.2, 0]} />
      <mesh geometry={GEO.bracketArm} material={housing} position={[0.15, 0.2, 0]} />
      <mesh geometry={body} material={housing} position={[0, pivot, 0]} />
      <mesh geometry={GEO.lens} material={lensMat} position={[0, front + 0.001, 0]} scale={lensR} />
      <group position={[0, front + 0.002, 0]}>{beam}</group>
    </>
  );
}
