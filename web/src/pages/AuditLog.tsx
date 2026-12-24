import { Text } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { KtDataTable } from '../kit/KtDataTable';
import { useFormat } from '../lib/format';
import { auditDetails } from '../lib/audit';

/** Settings > Activity log: every change by user, newest first. */
export function AuditLog() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const q = useQuery({ queryKey: ['audit'], queryFn: () => unwrap(api.GET('/api/v1/audit', { params: { query: { limit: 500 } } })) });
  return (
    <KtDataTable
      csvName="activity-log"
      rows={q.data ?? []}
      loading={q.isLoading}
      id={(r) => r.id}
      startSort={{ key: 'at', direction: 'desc' }}
      columns={[
        { key: 'at', title: t('f.when'), card: 'kv', value: (r) => r.at, render: (r) => fmt.dateTime(r.at) },
        { key: 'actorName', title: t('f.who'), card: 'title', filter: 'select', value: (r) => (r.actorKind === 'server' ? t('tabs.server') : r.actorName) },
        { key: 'action', title: t('f.action'), card: 'badge', filter: 'text', value: (r) => r.action },
        { key: 'target', title: t('f.target'), card: 'kv', filter: 'text', search: (r) => `${r.targetName ?? ''}\n${r.target}`, value: (r) => r.targetName || r.target, render: (r) => <span title={r.target}>{r.targetName || r.target}</span> },
        { key: 'details', title: t('f.auditDetails'), card: 'kv', filter: 'text', value: (r) => auditDetails(r.details), render: (r) => <Text size="sm" span lineClamp={3} style={{ overflowWrap: 'anywhere' }} title={auditDetails(r.details)}>{auditDetails(r.details)}</Text> },
      ]}
    />
  );
}
