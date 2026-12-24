import { useDocumentTitle } from '@mantine/hooks';
import { useQuery } from '@tanstack/react-query';
import { useEffect } from 'react';
import { api, unwrap, type Schemas } from '../api/client';

export type Branding = Schemas['Branding'];
export const BRANDING = ['branding'];

const KEPT = 'branding';
const kept = (): Branding | undefined => {
  try {
    return (JSON.parse(localStorage.getItem(KEPT) ?? 'null') as Branding | null) ?? undefined;
  } catch {
    return undefined;
  }
};

/** The name, colour and logo of this server; the last known ones until it answers. */
export function useBranding() {
  return useQuery({
    queryKey: BRANDING,
    queryFn: async () => {
      const b = await unwrap(api.GET('/api/v1/branding'));
      try { localStorage.setItem(KEPT, JSON.stringify(b)); } catch { /* a browser without storage shows the change a moment later */ }
      return b;
    },
    placeholderData: kept,
    staleTime: 60_000,
  }).data;
}

/** The logo, or the product's own icon. */
export const logoUrl = (b?: Branding) => (b?.logo ? `/api/v1/branding/logo?v=${b.logo.slice(0, 12)}` : '/icon.svg');

/** An uploaded picture of the branding, by its hash. */
export const pictureUrl = (kind: 'wordmark' | 'background', hash: string) => `/api/v1/branding/${kind}?v=${hash.slice(0, 12)}`;

/** The browser's title: where the person is, then the name of this server. */
export function useTitle(...where: (string | undefined | false | null)[]) {
  const name = useBranding()?.name;
  useDocumentTitle([...where, name].filter(Boolean).join(' · '));
}

/** The icon on the browser's tab. */
export function useTabIcon() {
  const b = useBranding(), own = !!b?.logo, logo = logoUrl(b);
  useEffect(() => {
    for (const l of document.querySelectorAll<HTMLLinkElement>('link[rel="icon"], link[rel="apple-touch-icon"]')) {
      l.removeAttribute('type');
      l.href = own ? logo : l.rel === 'icon' ? '/icon-small.svg' : '/apple-touch-icon.png';
    }
  }, [own, logo]);
}
