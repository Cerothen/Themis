import { Badge } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { useCapabilities } from '../api/hooks';
import { useRegistryText } from '../lib/registryText';
import { KtTip } from './KtTip';
import { minAndroid } from './support';

/**
 * Shows what a feature needs: on Android the lowest control tier and version, elsewhere the
 * system, with a word where it works only in part. `systems`: those the setting is for.
 */
export function KtSupportBadge({ feature, systems }: { feature: string; systems: string[] }) {
  const { t } = useTranslation();
  const { data } = useCapabilities();
  const word = useRegistryText();
  const f = data?.features?.find((x) => x.id === feature);
  if (!f || !data) return null;
  const tiers = data.tiers ?? [];
  const mech = [...(f.android.mechanisms ?? [])].sort(
    (a, b) => (tiers.find((t) => t.id === a.tier)?.order ?? 9) - (tiers.find((t) => t.id === b.tier)?.order ?? 9),
  )[0];
  const tier = tiers.find((t) => t.id === mech?.tier)?.name ?? mech?.tier ?? '';
  const android = `${word(tier)} · ${minAndroid(mech?.minSdk ?? 0)}+`;
  const others = (['ios', 'windows', 'macos'] as const).map((os) => ({ os, name: t(`os.${os}`), support: f[os]?.support ?? 'none' }));
  const label = systems.includes('android') ? android : others.filter((o) => systems.includes(o.os)).map((o) => (o.support === 'full' ? o.name : `${o.name} · ${t(`settings.support.${o.support}`)}`)).join(', ');
  return (
    <KtTip label={`${mech ? `${android} · ` : ''}${others.map((o) => `${o.name}: ${t(`settings.support.${o.support}`)}`).join(', ')}`} withArrow>
      <Badge size="xs" variant="light" color="gray">{label}</Badge>
    </KtTip>
  );
}
