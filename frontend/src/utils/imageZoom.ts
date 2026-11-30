/** Escalones de zoom de la vista previa de imágenes (1 = tamaño real de la imagen). */
export const ZOOM_STEPS = [0.1, 0.25, 0.33, 0.5, 0.67, 0.8, 1, 1.25, 1.5, 2, 2.5, 3, 4, 5];

/** El escalón siguiente (dir 1) o anterior (dir -1) a partir de la escala actual, sin salirse de los extremos. */
export function nextZoom(current: number, dir: 1 | -1): number {
  const margin = 0.005;
  if (dir === 1) return ZOOM_STEPS.find((z) => z > current + margin) ?? ZOOM_STEPS[ZOOM_STEPS.length - 1];
  return [...ZOOM_STEPS].reverse().find((z) => z < current - margin) ?? ZOOM_STEPS[0];
}
