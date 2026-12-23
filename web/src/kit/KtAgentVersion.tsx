import { Badge, Group, Tooltip } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { versionState } from '../lib/versions';

/** The version each system's devices should have: the default package under Settings, Agents. */
export function useAssignedVersions() {
  const q = useQuery({ queryKey: ['agents'], queryFn: () => unwrap(api.GET('/api/v1/agents')), staleTime: 60_000 });
  return (os: string) => q.data?.find((p) => p.os === os && p.isDefault)?.version;
}

/** The app version of a device, marked when it isn't the one the device should have. */
export function KtAgentVersion({ os, version }: { os: string; version: string }) {
  const { t } = useTranslation();
  const wanted = useAssignedVersions()(os);
  const state = versionState(version, wanted);
  return (
    <Group component="span" gap={6} display="inline-flex">
      <span>{version}</span>
      {state && (
        <Tooltip label={t(`dev.version.${state}Hint`, { version: wanted })} multiline maw={320}>
          <Badge component="span" size="sm" variant="light" color={state === 'old' ? 'orange' : 'blue'} style={{ flexShrink: 0 }}>{t(`dev.version.${state}`)}</Badge>
        </Tooltip>
      )}
    </Group>
  );
}
