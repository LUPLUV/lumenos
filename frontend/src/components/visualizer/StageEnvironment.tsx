import * as React from "react";
import * as THREE from "three";
import { Grid } from "@react-three/drei";
import type { ThreeEvent } from "@react-three/fiber";
import type { Stage, Truss } from "@/lib/api";
import { ACCENT, PODIUM_HEIGHT } from "./scene";

const TRUSS_SIZE = 0.3; // matches showfile.TrussSize
const CHORD_RADIUS = 0.024;
const LACING_RADIUS = 0.009;

/**
 * Dark studio: house floor with metric grid, stage podium, cyc, room outline,
 * trusses. onSurfaceClick receives clicks on the floor, deck and cyc (world
 * point), e.g. to aim moving heads.
 */
export function StageEnvironment({
  stage,
  onSurfaceClick,
}: {
  stage: Stage;
  onSurfaceClick?: (point: THREE.Vector3) => void;
}) {
  const surface = onSurfaceClick
    ? {
        onClick: (e: ThreeEvent<MouseEvent>) => {
          e.stopPropagation();
          onSurfaceClick(e.point.clone());
        },
      }
    : {};
  const { width: w, depth: d, height: h } = stage;

  const roomEdges = React.useMemo(() => {
    const box = new THREE.BoxGeometry(w, h, d);
    const edges = new THREE.EdgesGeometry(box);
    box.dispose();
    return edges;
  }, [w, h, d]);
  React.useEffect(() => () => roomEdges.dispose(), [roomEdges]);

  return (
    <>
      <color attach="background" args={["#050608"]} />
      <fog attach="fog" args={["#050608", 30, 90]} />
      <ambientLight intensity={0.22} />
      <hemisphereLight args={["#2a3242", "#050505", 0.8]} />
      <directionalLight position={[6, 12, 10]} intensity={0.35} />

      {/* House floor + infinite metric grid (1 m cells, 5 m sections). */}
      <mesh rotation={[-Math.PI / 2, 0, 0]} position={[0, -PODIUM_HEIGHT, 0]} {...surface}>
        <planeGeometry args={[400, 400]} />
        <meshStandardMaterial color="#08090b" roughness={1} />
      </mesh>
      <Grid
        position={[0, -PODIUM_HEIGHT + 0.002, 0]}
        infiniteGrid
        cellSize={1}
        sectionSize={5}
        cellThickness={0.6}
        sectionThickness={1}
        cellColor="#161a20"
        sectionColor="#262c36"
        fadeDistance={70}
        fadeStrength={1.5}
      />

      {/* Stage podium: deck top at y = 0. */}
      <mesh position={[0, -PODIUM_HEIGHT / 2, -d / 2]} {...surface}>
        <boxGeometry args={[w, PODIUM_HEIGHT, d]} />
        <meshStandardMaterial color="#17191d" roughness={0.85} metalness={0.05} />
      </mesh>
      <Grid
        position={[0, 0.003, -d / 2]}
        args={[w, d]}
        cellSize={0.5}
        sectionSize={1}
        cellThickness={0.5}
        sectionThickness={0.9}
        cellColor="#21252c"
        sectionColor="#2f3540"
        fadeDistance={200}
        fadeStrength={0}
      />
      {/* Downstage edge marker. */}
      <mesh position={[0, 0.006, -0.01]}>
        <boxGeometry args={[w, 0.012, 0.02]} />
        <meshBasicMaterial color={ACCENT} toneMapped={false} transparent opacity={0.6} />
      </mesh>

      {/* Cyclorama: catches washes so colours are readable. */}
      <mesh position={[0, h / 2, -d - 0.02]} {...surface}>
        <planeGeometry args={[w, h]} />
        <meshStandardMaterial color="#3c414a" roughness={0.95} />
      </mesh>

      {/* Room volume (stage width × height × depth). */}
      <lineSegments geometry={roomEdges} position={[0, h / 2, -d / 2]}>
        <lineBasicMaterial color="#2a303a" transparent opacity={0.55} />
      </lineSegments>

      {stage.trusses?.map((t) => (
        <TrussFrame key={t.id} truss={t} />
      ))}
    </>
  );
}

/* ------------------------------------------------------------------ truss */

interface Segment {
  a: THREE.Vector3;
  b: THREE.Vector3;
}

/**
 * Box-truss section from `from` to `to`: four chords at the given (u, v)
 * offsets in the perpendicular plane plus zig-zag lacing on each face.
 */
function boxTruss(
  from: THREE.Vector3,
  to: THREE.Vector3,
  u: THREE.Vector3,
  v: THREE.Vector3,
  corners: [number, number][],
  chords: Segment[],
  lacing: Segment[],
) {
  const at = (p: THREE.Vector3, [cu, cv]: [number, number]) => p.clone().addScaledVector(u, cu).addScaledVector(v, cv);
  for (const c of corners) chords.push({ a: at(from, c), b: at(to, c) });
  const len = from.distanceTo(to);
  const steps = Math.max(1, Math.round(len / TRUSS_SIZE));
  const dir = to.clone().sub(from).divideScalar(steps);
  for (let f = 0; f < corners.length; f++) {
    const c0 = corners[f];
    const c1 = corners[(f + 1) % corners.length];
    for (let i = 0; i < steps; i++) {
      const p0 = from.clone().addScaledVector(dir, i);
      const p1 = from.clone().addScaledVector(dir, i + 1);
      const [s, e] = i % 2 === 0 ? [c0, c1] : [c1, c0];
      lacing.push({ a: at(p0, s), b: at(p1, e) });
    }
  }
}

function trussSegments(t: Truss) {
  const chords: Segment[] = [];
  const lacing: Segment[] = [];
  const s = TRUSS_SIZE;
  const y = t.center.y;
  const x0 = t.center.x - t.width / 2;
  const x1 = t.center.x + t.width / 2;
  const z0 = t.center.z - t.depth / 2;
  const z1 = t.center.z + t.depth / 2;
  const up = new THREE.Vector3(0, 1, 0);
  const X = new THREE.Vector3(1, 0, 0);
  const Z = new THREE.Vector3(0, 0, 1);
  // Horizontal bars: bottom chords at the trim height y, top chords at y + s.
  const bar: [number, number][] = [
    [-s / 2, 0],
    [s / 2, 0],
    [s / 2, s],
    [-s / 2, s],
  ];
  boxTruss(new THREE.Vector3(x0, y, z1), new THREE.Vector3(x1, y, z1), Z, up, bar, chords, lacing);
  boxTruss(new THREE.Vector3(x0, y, z0), new THREE.Vector3(x1, y, z0), Z, up, bar, chords, lacing);
  boxTruss(new THREE.Vector3(x0, y, z0), new THREE.Vector3(x0, y, z1), X, up, bar, chords, lacing);
  boxTruss(new THREE.Vector3(x1, y, z0), new THREE.Vector3(x1, y, z1), X, up, bar, chords, lacing);
  if (t.towers) {
    const leg: [number, number][] = [
      [-s / 2, -s / 2],
      [s / 2, -s / 2],
      [s / 2, s / 2],
      [-s / 2, s / 2],
    ];
    for (const [x, z] of [
      [x0, z0],
      [x1, z0],
      [x0, z1],
      [x1, z1],
    ]) {
      // Towers stand outside the frame corners, from the deck to the top chord.
      const ox = x < t.center.x ? -s : s;
      const oz = z < t.center.z ? -s : s;
      boxTruss(
        new THREE.Vector3(x + ox, 0, z + oz),
        new THREE.Vector3(x + ox, y + s, z + oz),
        X,
        Z,
        leg,
        chords,
        lacing,
      );
    }
  }
  return { chords, lacing };
}

const tubeGeometry = new THREE.CylinderGeometry(1, 1, 1, 6, 1);
const trussMaterial = new THREE.MeshStandardMaterial({ color: "#8a9099", metalness: 0.85, roughness: 0.35 });

function Tubes({ segments, radius }: { segments: Segment[]; radius: number }) {
  const ref = React.useRef<THREE.InstancedMesh>(null);
  React.useLayoutEffect(() => {
    const mesh = ref.current;
    if (!mesh) return;
    const m = new THREE.Matrix4();
    const q = new THREE.Quaternion();
    const yAxis = new THREE.Vector3(0, 1, 0);
    const dir = new THREE.Vector3();
    const mid = new THREE.Vector3();
    const scale = new THREE.Vector3();
    segments.forEach((seg, i) => {
      dir.subVectors(seg.b, seg.a);
      const len = dir.length();
      q.setFromUnitVectors(yAxis, dir.normalize());
      mid.addVectors(seg.a, seg.b).multiplyScalar(0.5);
      m.compose(mid, q, scale.set(radius, len, radius));
      mesh.setMatrixAt(i, m);
    });
    mesh.instanceMatrix.needsUpdate = true;
    mesh.computeBoundingSphere();
  }, [segments, radius]);
  return (
    <instancedMesh
      ref={ref}
      args={[tubeGeometry, trussMaterial, segments.length]}
      key={segments.length}
      raycast={() => null}
    />
  );
}

function TrussFrame({ truss }: { truss: Truss }) {
  const { chords, lacing } = React.useMemo(() => trussSegments(truss), [truss]);
  return (
    <group>
      <Tubes segments={chords} radius={CHORD_RADIUS} />
      <Tubes segments={lacing} radius={LACING_RADIUS} />
    </group>
  );
}
