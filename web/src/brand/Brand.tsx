import { Center, Loader, Stack, Text, useMantineColorScheme, type MantineLoaderComponent, type TextProps } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { forwardRef, type ReactNode } from 'react';
import { logoUrl, pictureUrl, useBranding } from '../app/branding';
import { LOOK, scene, sceneColor, type Scene, type Scheme } from '../../../shared/brand/look';

const { mark, wordmark, colors } = LOOK;
const useScheme = (): Scheme => (useMantineColorScheme().colorScheme === 'light' ? 'light' : 'dark');

/** The logo without its ground. Only the product's own; a server's logo is a picture. */
function Mark({ height, main, waiting }: { height: number; main: string; waiting?: boolean }) {
  return (
    <svg viewBox="48 40 416 432" height={height} aria-hidden="true" style={{ display: 'block' }}>
      <path fill={main} fillRule="evenodd" d={mark.roof + mark.left + mark.right + mark.base} />
      <path fill={colors.accent} d={mark.child} />
      {waiting && <g fill={colors.accent}>{mark.waves.map((d) => <path key={d} className="kt-wave" d={d} />)}</g>}
    </svg>
  );
}

/** The server's logo, or the product's. */
export function BrandLogo({ height, waiting }: { height: number; waiting?: boolean }) {
  const b = useBranding(), scheme = useScheme();
  if (b?.logo) return <img src={logoUrl(b)} alt="" height={height} width={height} className={waiting ? 'kt-breathe' : undefined} style={{ objectFit: 'contain' }} />;
  return <Mark height={height} main={sceneColor('temple', scheme, b?.color)} waiting={waiting} />;
}

/** The server's name as it is written: its own wordmark, the product's, or plain letters. */
export function BrandName({ height, ...text }: { height: number } & TextProps) {
  const b = useBranding(), scheme = useScheme();
  if (!b) return null;
  const size = { height, maxWidth: '100%', display: 'block' } as const;
  if (b.wordmark) return <img src={pictureUrl('wordmark', b.wordmark)} alt={b.name} style={{ ...size, objectFit: 'contain' }} />;
  if (b.name !== LOOK.name) return <Text fw={700} ff="heading" fz={height * 0.95} lh={1.2} truncate {...text}>{b.name}</Text>;
  return (
    <svg viewBox={`0 0 ${wordmark.w} ${wordmark.h}`} role="img" aria-label={b.name} style={size}>
      <path fill={scheme === 'dark' ? colors.paper : sceneColor('near', 'dark', b.color)} d={wordmark.main} />
      <path fill={colors.accent} d={wordmark.dot} />
    </svg>
  );
}

function Picture({ of, main, className, own, scheme }: { of: Scene; main?: string; className: string; own: boolean; scheme: Scheme }) {
  const c = (role: string) => sceneColor(role, scheme, main);
  return (
    <svg className={className} viewBox={`0 0 ${of.w} ${of.h}`} preserveAspectRatio="xMidYMax slice" aria-hidden="true">
      {of.items.filter((i) => own || !i.own).map((i, n) => (i.f
        ? <path key={n} fill={c(i.f)} fillRule={i.own ? 'evenodd' : undefined} d={i.d} />
        : <path key={n} fill="none" stroke={c(i.s!)} strokeWidth={i.w} d={i.d} />))}
    </svg>
  );
}

/** The background that Settings > Branding chose, behind a whole page. For pages that are little else, such as sign-in. */
export function BrandScene({ className = 'kt-scene', quiet }: { /** Where it goes instead of behind the page. */ className?: string; /** Without the logo, where something stands in front of it. */ quiet?: boolean }) {
  const b = useBranding(), scheme = useScheme();
  const upright = useMediaQuery('(max-aspect-ratio: 1/1)', undefined, { getInitialValueInEffect: false });
  if (!b || b.background === 'plain') return null;
  if (b.background === 'picture') return <img className={className} src={pictureUrl('background', b.picture)} alt="" />;
  return <Picture className={className} of={scene(b.background === 'blocks' ? 'blocks' : upright ? 'hillTall' : 'hillWide')} main={b.color} own={!b.logo && !quiet} scheme={scheme} />;
}

/** How a background looks, for the settings. */
export function BrandSample({ background, color }: { background: string; color: string }) {
  const b = useBranding(), scheme = useScheme();
  if (!b || background === 'plain') return null;
  const box = 'kt-sample';
  if (background === 'picture') return b.picture ? <img className={box} src={pictureUrl('background', b.picture)} alt="" /> : null;
  return <Picture className={box} of={scene(background === 'blocks' ? 'blocks' : 'hillWide')} main={color} own={!b.logo} scheme={scheme} />;
}

/** A quiet strip at the foot of the menu, where the background is one of the drawn ones. */
export function BrandFoot() {
  const b = useBranding(), scheme = useScheme();
  if (b?.background !== 'hill' && b?.background !== 'blocks') return null;
  return <Picture className="kt-foot" of={scene('foot')} main={b.color} own={!b.logo} scheme={scheme} />;
}

/** While a page, the app or a connection starts. */
export function Waiting({ children, height = 72 }: { children?: ReactNode; height?: number }) {
  return (
    <Center py="md" role="status"><Stack align="center" gap="sm"><BrandLogo height={height} waiting />{children && <Text size="sm" c="dimmed">{children}</Text>}</Stack></Center>
  );
}

/** What stands where a list has nothing to show. */
export function Nothing({ children }: { children: ReactNode }) {
  return <Stack align="center" gap={6} opacity={0.75}><div style={{ opacity: 0.45, filter: 'grayscale(.6)' }}><BrandLogo height={40} /></div><Text size="sm" c="dimmed">{children}</Text></Stack>;
}

/** The small sign of waiting, in the colour of what it stands in: Mantine's `family` loader. */
export const FamilyLoader: MantineLoaderComponent = forwardRef(({ style, ...p }, ref) => (
  <svg {...p} ref={ref} viewBox="72 160 368 296" fill="var(--loader-color)" style={{ height: 'var(--loader-size)', width: 'auto', overflow: 'visible', ...(style as object) }}>
    {[mark.left, mark.child, mark.right].map((d) => <path key={d} className="kt-hop" d={d} />)}
  </svg>
));
FamilyLoader.displayName = 'FamilyLoader';
export const loaders = { ...Loader.defaultLoaders, family: FamilyLoader };
