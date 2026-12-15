import { SimpleGrid, Text } from '@mantine/core';
import { useCapabilities, useMe, useVersion } from '../api/hooks';
import { KtCard } from '../kit';
import { TimeRequests } from './TimeRequests';

export function DashboardPage() {
  const me = useMe();
  const version = useVersion();
  const caps = useCapabilities();
  return (
    <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
      <KtCard title="Requests for more time">
        <TimeRequests />
      </KtCard>
      <KtCard title="Welcome" description="Devices, children and schedules will show here as they are added.">
        <Text>Signed in as {me.data?.displayName}.</Text>
      </KtCard>
      <KtCard title="Server">
        <Text size="sm">Version {version.data?.server}</Text>
        <Text size="sm" c="dimmed">
          TLS mode: {version.data?.tls.mode}
        </Text>
      </KtCard>
      <KtCard title="Capabilities">
        <Text size="sm">{caps.data?.features?.length ?? 0} features tracked across {caps.data?.tiers?.length ?? 0} control tiers.</Text>
      </KtCard>
    </SimpleGrid>
  );
}
