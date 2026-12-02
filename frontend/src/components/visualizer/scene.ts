import * as THREE from "three";
import type { Stage } from "@/lib/api";

/** Height of the stage deck above the house floor (visual only), metres. */
export const PODIUM_HEIGHT = 1;
/** Beam cone length, metres. */
export const BEAM_LENGTH = 22;
/** Real SpotLights are expensive; fixtures beyond this get beams only. */
export const MAX_SPOTLIGHTS = 16;

export const DEG = Math.PI / 180;

/** Console amber, matching --primary. */
export const ACCENT = "#ffb020";

export const FALLBACK_STAGE: Stage = { width: 10, depth: 6, height: 5, haze: 0.35, trusses: [], pois: [] };

/** Shared geometries (never disposed: they live as long as the app). */
export const GEO = {
  parBody: new THREE.CylinderGeometry(0.11, 0.1, 0.3, 24),
  parBezel: new THREE.TorusGeometry(0.1, 0.012, 8, 24),
  washBody: new THREE.CylinderGeometry(0.16, 0.13, 0.26, 28),
  dimmerBody: new THREE.CylinderGeometry(0.09, 0.1, 0.4, 20),
  lens: new THREE.CircleGeometry(1, 28).rotateX(-Math.PI / 2),
  bracketArm: new THREE.BoxGeometry(0.02, 0.26, 0.04),
  bracketBar: new THREE.BoxGeometry(0.3, 0.02, 0.04),
  clamp: new THREE.CylinderGeometry(0.035, 0.035, 0.08, 12),
  mhBase: new THREE.BoxGeometry(0.36, 0.12, 0.28),
  mhYokePlate: new THREE.CylinderGeometry(0.09, 0.09, 0.04, 20),
  mhYokeArm: new THREE.BoxGeometry(0.05, 0.3, 0.12),
  mhHead: new THREE.CylinderGeometry(0.13, 0.11, 0.34, 24),
  selectRing: new THREE.TorusGeometry(0.26, 0.008, 6, 48).rotateX(Math.PI / 2),
};

/** Camera position and target for a preset, framed on the stage. */
export function cameraPose(preset: "front" | "top" | "side" | "reset", st: Stage) {
  const cz = -st.depth / 2;
  const span = Math.max(st.width, st.height * 1.6, 4);
  switch (preset) {
    case "front":
      return { position: new THREE.Vector3(0, 1.6, span * 1.15 + 2), target: new THREE.Vector3(0, st.height * 0.4, cz) };
    case "top":
      return {
        position: new THREE.Vector3(0, Math.max(st.width, st.depth) * 1.25 + st.height, cz + 0.01),
        target: new THREE.Vector3(0, 0, cz),
      };
    case "side":
      return {
        position: new THREE.Vector3(Math.max(st.depth, st.height * 1.6) * 1.2 + st.width / 2 + 2, st.height * 0.5, cz),
        target: new THREE.Vector3(0, st.height * 0.4, cz),
      };
    case "reset":
      return {
        position: new THREE.Vector3(st.width * 0.75, st.height * 1.3 + 1, span * 0.95 + 3),
        target: new THREE.Vector3(0, st.height * 0.25, cz),
      };
  }
}
