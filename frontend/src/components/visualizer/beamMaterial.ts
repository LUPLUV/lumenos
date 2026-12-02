import * as THREE from "three";

// Volumetric-looking light cone: an open cylinder rendered with additive
// blending. Brightness falls off along the beam and towards the silhouette
// (soft edges), scales with haze and is cut where the beam passes below the
// stage deck or the house floor, or behind the cyclorama.

const vertexShader = /* glsl */ `
  varying float vAlong;
  varying vec3 vNormalV;
  varying vec3 vViewDir;
  varying vec3 vWorld;

  void main() {
    // The beam geometry spans y = 0 (lens) .. 1 (far end).
    vAlong = position.y;
    vec4 world = modelMatrix * vec4(position, 1.0);
    vWorld = world.xyz;
    vec4 mv = viewMatrix * world;
    vNormalV = normalize(normalMatrix * normal);
    vViewDir = normalize(-mv.xyz);
    gl_Position = projectionMatrix * mv;
  }
`;

const fragmentShader = /* glsl */ `
  uniform vec3 uColor;
  uniform float uIntensity;
  uniform float uHaze;
  // Deck footprint (minX, maxX, minZ, maxZ); deck top is y = 0.
  uniform vec4 uDeck;
  uniform float uHouseFloor;
  // Height of the cyclorama on the upstage edge (z = uDeck.z).
  uniform float uCycHeight;
  // World position of the lens (beam origin).
  uniform vec3 uOrigin;

  varying float vAlong;
  varying vec3 vNormalV;
  varying vec3 vViewDir;
  varying vec3 vWorld;

  void main() {
    bool onDeck = vWorld.x > uDeck.x && vWorld.x < uDeck.y && vWorld.z > uDeck.z && vWorld.z < uDeck.w;
    float floorY = onDeck ? 0.0 : uHouseFloor;
    if (vWorld.y < floorY) discard;
    // Beams stop at the cyclorama: discard points whose ray from the lens
    // crossed the cyc plane (z = uDeck.z) inside the wall.
    if (uOrigin.z > uDeck.z && vWorld.z < uDeck.z) {
      float t = (uDeck.z - uOrigin.z) / (vWorld.z - uOrigin.z);
      vec3 hit = mix(uOrigin, vWorld, t);
      if (hit.x > uDeck.x && hit.x < uDeck.y && hit.y > 0.0 && hit.y < uCycHeight) discard;
    }

    vec3 n = normalize(vNormalV);
    if (!gl_FrontFacing) n = -n;
    float facing = abs(dot(n, normalize(vViewDir)));
    float edge = facing * facing;
    float along = pow(1.0 - clamp(vAlong, 0.0, 1.0), 1.6);
    float nearLens = smoothstep(0.0, 0.015, vAlong);
    float floorFade = smoothstep(floorY, floorY + 0.2, vWorld.y);

    float a = uIntensity * uHaze * edge * along * nearLens * floorFade * 0.55;
    gl_FragColor = vec4(uColor, a);
    #include <colorspace_fragment>
  }
`;

export type BeamMaterial = THREE.ShaderMaterial & {
  uniforms: {
    uColor: { value: THREE.Color };
    uIntensity: { value: number };
    uHaze: { value: number };
    uDeck: { value: THREE.Vector4 };
    uHouseFloor: { value: number };
    uCycHeight: { value: number };
    uOrigin: { value: THREE.Vector3 };
  };
};

export function createBeamMaterial(): BeamMaterial {
  return new THREE.ShaderMaterial({
    vertexShader,
    fragmentShader,
    uniforms: {
      uColor: { value: new THREE.Color(1, 1, 1) },
      uIntensity: { value: 0 },
      uHaze: { value: 0.35 },
      uDeck: { value: new THREE.Vector4(-5, 5, -6, 0) },
      uHouseFloor: { value: -1 },
      uCycHeight: { value: 5 },
      uOrigin: { value: new THREE.Vector3() },
    },
    transparent: true,
    depthWrite: false,
    blending: THREE.AdditiveBlending,
    side: THREE.DoubleSide,
    fog: false,
  }) as BeamMaterial;
}

/** Unit beam: open cone from a small lens (y = 0) to radius 1 at y = 1. */
export function createBeamGeometry(): THREE.BufferGeometry {
  const g = new THREE.CylinderGeometry(1, 0.012, 1, 32, 12, true);
  g.translate(0, 0.5, 0);
  return g;
}
