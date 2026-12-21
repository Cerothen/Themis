import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { KtDataTable } from '../kit/KtDataTable';
import { useFormat } from '../lib/format';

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
      columns={[
        { key: 'at', title: t('f.when'), card: 'kv', value: (r) => r.at, render: (r) => fmt.dateTime(r.at) },
        { key: 'actorName', title: t('f.who'), card: 'title', filter: 'select', value: (r) => r.actorName },
        { key: 'action', title: t('f.action'), card: 'badge', filter: 'text', value: (r) => r.action },
        { key: 'target', title: t('f.target'), card: 'kv', filter: 'text', value: (r) => r.target },
      ]}
    />
  );
}
