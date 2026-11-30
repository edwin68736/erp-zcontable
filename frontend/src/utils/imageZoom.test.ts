import { describe, expect, it } from 'vitest';
import { nextZoom, ZOOM_STEPS } from './imageZoom';

describe('zoom de imágenes', () => {
  it('sube y baja por escalones desde cualquier escala', () => {
    expect(nextZoom(0.57, 1)).toBe(0.67);
    expect(nextZoom(0.57, -1)).toBe(0.5);
    expect(nextZoom(1, 1)).toBe(1.25);
    expect(nextZoom(1, -1)).toBe(0.8);
  });

  it('no se sale de los extremos', () => {
    expect(nextZoom(5, 1)).toBe(5);
    expect(nextZoom(ZOOM_STEPS[0], -1)).toBe(ZOOM_STEPS[0]);
  });
});
