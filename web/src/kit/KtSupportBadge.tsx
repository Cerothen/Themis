import { Badge } from '@mantine/core';
import { useCapabilities } from '../api/hooks';
import { useRegistryText } from '../lib/registryText';
import { KtTip } from './KtTip';
import { minAndroid } from './support';

/** Shows the lowest control tier and Android version a feature needs. */
export function KtSupportBadge({ feature }: { feature: string }) {
  const { data } = useCapabilities();
  const word = useRegistryText();
  const f = data?.features?.find((x) => x.id === feature);
  if (!f || !data) return null;
  const tiers = data.tiers ?? [];
  const mech = [...(f.android.mechanisms ?? [])].sort(
    (a, b) => (tiers.find((t) => t.id === a.tier)?.order ?? 9) - (tiers.find((t) => t.id === b.tier)?.order ?? 9),
  )[0];
  const tier = tiers.find((t) => t.id === mech?.tier)?.name ?? mech?.tier ?? '';
  return (
    <KtTip label={`${word(tier)} · ${minAndroid(mech?.minSdk ?? 0)}+ · iOS: ${f.ios.support}, Windows: ${f.windows?.support ?? '-'}, macOS: ${f.macos?.support ?? '-'}`} withArrow>
      <Badge size="xs" variant="light" color="gray">
        {word(tier)} · {minAndroid(mech?.minSdk ?? 0)}+
      </Badge>
    </KtTip>
  );
}
