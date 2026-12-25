// Quaternion and camera helpers shared by the scene, the dodge pass and the renderer.
// Quaternions are plain [x, y, z, w] arrays; points are plain [x, y, z] arrays.

// The camera sits on +z looking back at the origin, with a fixed vertical field of view.
export const CAMERA_Z = 12;
export const HALF_FOV = 0.3054;

// Focal length in pixels: world units at depth d cover focalLength / d pixels.
export function focalLength(viewportHeight) {
  return viewportHeight / 2 / Math.tan(HALF_FOV);
}

// How many pixels one world unit covers on the z = 0 plane.
export function pixelsPerUnit(viewportHeight) {
  return focalLength(viewportHeight) / CAMERA_Z;
}

// Half the visible width in world units on the z = 0 plane.
export function halfViewWidth(aspect) {
  return CAMERA_Z * Math.tan(HALF_FOV) * aspect;
}

export function quatMultiply(a, b) {
  return [
    a[3] * b[0] + a[0] * b[3] + a[1] * b[2] - a[2] * b[1],
    a[3] * b[1] - a[0] * b[2] + a[1] * b[3] + a[2] * b[0],
    a[3] * b[2] + a[0] * b[1] - a[1] * b[0] + a[2] * b[3],
    a[3] * b[3] - a[0] * b[0] - a[1] * b[1] - a[2] * b[2],
  ];
}

export function quatFromAxis(x, y, z, angle) {
  const s = Math.sin(angle / 2);
  return [x * s, y * s, z * s, Math.cos(angle / 2)];
}

export const quatX = angle => quatFromAxis(1, 0, 0, angle);
export const quatY = angle => quatFromAxis(0, 1, 0, angle);
export const quatZ = angle => quatFromAxis(0, 0, 1, angle);

const cross = (a, b) => [
  a[1] * b[2] - a[2] * b[1],
  a[2] * b[0] - a[0] * b[2],
  a[0] * b[1] - a[1] * b[0],
];

export function quatRotate(q, p) {
  const [x, y, z, w] = q;
  const t = cross([x, y, z], p).map((v, i) => v + w * p[i]);
  const u = cross([x, y, z], t);
  return p.map((v, i) => v + 2 * u[i]);
}

// Normalised lerp, taking the short way round.
export function quatNlerp(a, b, t) {
  const dot = a[0] * b[0] + a[1] * b[1] + a[2] * b[2] + a[3] * b[3];
  const sign = dot < 0 ? -1 : 1;
  const r = a.map((v, i) => v + (b[i] * sign - v) * t);
  const len = Math.hypot(...r);
  return r.map(v => v / len);
}

export const clamp01 = v => Math.max(0, Math.min(1, v));
export const smoothstep = t => t * t * (3 - 2 * t);
export const smootherstep = t => t * t * t * (t * (t * 6 - 15) + 10);
