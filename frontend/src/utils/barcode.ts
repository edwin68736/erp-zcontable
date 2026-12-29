import JsBarcode from 'jsbarcode';

/**
 * Código de barras Code 128 de un libro (TIPO-RUC-NN). `moduleWidth` es el ancho en píxeles de la barra más fina:
 * en una ticketera de 203 dpi conviene 2 o 3 puntos para que el lector la lea sin dudar.
 */
export function barcodeCanvas(value: string, opts: { moduleWidth?: number; height?: number; margin?: number } = {}): HTMLCanvasElement {
  const canvas = document.createElement('canvas');
  JsBarcode(canvas, value, {
    format: 'CODE128',
    width: opts.moduleWidth ?? 2,
    height: opts.height ?? 80,
    displayValue: false,
    margin: opts.margin ?? 0,
    background: '#ffffff',
    lineColor: '#000000',
  });
  return canvas;
}

export function barcodeDataUrl(value: string, opts?: { moduleWidth?: number; height?: number; margin?: number }): string {
  return barcodeCanvas(value, opts).toDataURL('image/png');
}
