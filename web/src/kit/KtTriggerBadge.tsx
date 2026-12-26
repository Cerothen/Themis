import { Badge } from '@mantine/core';
import { IconBoltFilled } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { KtTip } from './KtTip';

/** Marks a policy that applies only while its triggers are met; `active` says whether they are now. */
export function KtTriggerBadge({ active }: { active?: boolean }) {
  const { t } = useTranslation();
  return (
    <KtTip label={t('trg.badge')} withArrow>
      <Badge size="sm" variant="light" color={active === false ? 'gray' : 'orange'} tt="none" style={{ flexShrink: 0 }} leftSection={<IconBoltFilled size={12} />}>
        {t(active === undefined ? 'trg.only' : active ? 'trg.activeNow' : 'trg.waiting')}
      </Badge>
    </KtTip>
  );
}
