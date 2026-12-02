import * as React from "react";
import * as THREE from "three";
import { Html } from "@react-three/drei";
import type { POI } from "@/lib/api";
import { ACCENT } from "./scene";

const marker = new THREE.OctahedronGeometry(0.12, 0);
const stemMaterial = new THREE.LineBasicMaterial({ color: "#3ab8ff", transparent: true, opacity: 0.35 });

/** Points of interest: click one to aim the selected moving heads at it. */
export function POIMarkers({ pois, onPick }: { pois: POI[]; onPick: (poi: POI) => void }) {
  return (
    <>
      {pois.map((p) => (
        <POIMarker key={p.id} poi={p} onPick={onPick} />
      ))}
    </>
  );
}

function POIMarker({ poi, onPick }: { poi: POI; onPick: (poi: POI) => void }) {
  const [hover, setHover] = React.useState(false);
  const color = poi.color || "#3ab8ff";
  const stem = React.useMemo(() => {
    // A thin line down to the floor shows where the point is in plan.
    const g = new THREE.BufferGeometry().setFromPoints([
      new THREE.Vector3(0, 0, 0),
      new THREE.Vector3(0, -poi.position.y, 0),
    ]);
    return g;
  }, [poi.position.y]);
  React.useEffect(() => () => stem.dispose(), [stem]);

  return (
    <group position={[poi.position.x, poi.position.y, poi.position.z]}>
      <mesh
        geometry={marker}
        onClick={(e) => {
          e.stopPropagation();
          onPick(poi);
        }}
        onPointerOver={(e) => {
          e.stopPropagation();
          setHover(true);
          document.body.style.cursor = "pointer";
        }}
        onPointerOut={() => {
          setHover(false);
          document.body.style.cursor = "";
        }}
      >
        <meshBasicMaterial color={hover ? ACCENT : color} toneMapped={false} transparent opacity={0.9} />
      </mesh>
      <lineSegments geometry={stem} material={stemMaterial} raycast={() => null} />
      <Html position={[0, 0.28, 0]} center zIndexRange={[15, 0]} style={{ pointerEvents: "none" }}>
        <div
          className={
            "whitespace-nowrap rounded-sm border px-1 text-[10px] leading-4 " +
            (hover ? "border-primary bg-primary/20 text-primary" : "border-info/40 bg-background/70 text-info")
          }
        >
          {poi.name}
        </div>
      </Html>
    </group>
  );
}

/** Short-lived ring where the heads were aimed. */
export function AimMarker({ point }: { point: THREE.Vector3 | null }) {
  if (!point) return null;
  return (
    <mesh position={point} rotation={[-Math.PI / 2, 0, 0]} raycast={() => null}>
      <ringGeometry args={[0.18, 0.24, 32]} />
      <meshBasicMaterial color={ACCENT} toneMapped={false} side={THREE.DoubleSide} transparent opacity={0.9} />
    </mesh>
  );
}
