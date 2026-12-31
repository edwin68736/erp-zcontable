import { useEffect, useMemo, useState } from 'react';
import { loadCardImage, type CardImage } from '../../utils/birthdayCard';
import { designImageSources, type CardDesign } from '../../utils/cardDesign';

export interface LoadedCardImages {
  logo: CardImage | null;
  images: Map<string, CardImage | null>;
}

/** Carga el logo del estudio y las imágenes que usa el diseño (como Blob, para poder exportar el canvas a PNG). */
export function useCardImages(design: CardDesign, logoUrl: string | undefined): LoadedCardImages {
  const [loaded, setLoaded] = useState<LoadedCardImages>({ logo: null, images: new Map() });
  const sourcesKey = useMemo(() => designImageSources(design).join('|'), [design]);
  useEffect(() => {
    let cancelled = false;
    const srcs = sourcesKey ? sourcesKey.split('|') : [];
    void (async () => {
      const [logo, ...imgs] = await Promise.all([loadCardImage(logoUrl), ...srcs.map((s) => loadCardImage(s))]);
      if (!cancelled) setLoaded({ logo, images: new Map(srcs.map((s, i) => [s, imgs[i]])) });
    })();
    return () => {
      cancelled = true;
    };
  }, [sourcesKey, logoUrl]);
  return loaded;
}
