import * as React from "react";
import * as THREE from "three";
import { useFrame, useThree } from "@react-three/fiber";
import type { OrbitControls as OrbitControlsImpl } from "three-stdlib";
import { useConsole } from "@/store/console";
import { useVisualizer } from "@/store/visualizer";
import { FALLBACK_STAGE, cameraPose } from "./scene";

const DURATION = 0.6; // seconds

interface Flight {
  fromPos: THREE.Vector3;
  toPos: THREE.Vector3;
  fromTarget: THREE.Vector3;
  toTarget: THREE.Vector3;
  t: number;
}

const ease = (t: number) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2);

/** Moves the camera to the requested preset (Front/FOH, Top, Side, Reset). */
export function CameraRig() {
  const camera = useThree((s) => s.camera);
  const controls = useThree((s) => s.controls) as OrbitControlsImpl | null;
  const request = useVisualizer((s) => s.camera);
  const flight = React.useRef<Flight | null>(null);
  const placed = React.useRef(false);

  React.useEffect(() => {
    if (!controls) return;
    const stage = useConsole.getState().stage ?? FALLBACK_STAGE;
    const pose = cameraPose(placed.current ? request.preset : "reset", stage);
    if (!placed.current) {
      // First frame: jump, don't fly.
      camera.position.copy(pose.position);
      controls.target.copy(pose.target);
      controls.update();
      placed.current = true;
      return;
    }
    flight.current = {
      fromPos: camera.position.clone(),
      toPos: pose.position,
      fromTarget: controls.target.clone(),
      toTarget: pose.target,
      t: 0,
    };
  }, [request.seq, request.preset, controls, camera]);

  useFrame((_, delta) => {
    const f = flight.current;
    if (!f || !controls) return;
    f.t = Math.min(1, f.t + delta / DURATION);
    const k = ease(f.t);
    camera.position.lerpVectors(f.fromPos, f.toPos, k);
    controls.target.lerpVectors(f.fromTarget, f.toTarget, k);
    controls.update();
    if (f.t >= 1) flight.current = null;
  });

  return null;
}
