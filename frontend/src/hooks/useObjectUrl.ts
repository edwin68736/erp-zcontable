import { useEffect, useState } from 'react';

/**
 * blob: URL de un archivo o blob (vista previa de una imagen elegida o descargada), liberado al cambiar o desmontar.
 * Sin archivo devuelve null.
 */
export function useObjectUrl(source: Blob | null | undefined): string | null {
  const [url, setUrl] = useState<string | null>(null);

  useEffect(() => {
    if (!source) {
      setUrl(null);
      return;
    }
    const created = URL.createObjectURL(source);
    setUrl(created);
    return () => URL.revokeObjectURL(created);
  }, [source]);

  return url;
}
