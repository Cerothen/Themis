import { SimpleGrid, Stack, Text } from '@mantine/core';
import { useCapabilities, useVersion } from '../api/hooks';
import { KtCard } from '../kit';
import { RightNow } from './RightNow';
import { TimeRequests } from './TimeRequests';
import { ChoreChecks } from './ChoreChecks';
import { TempWindowPanel } from './TempWindows';
import { TimeBankPanel } from './TimeBank';

export function DashboardPage() {
  const version = useVersion();
  const caps = useCapabilities();
  return (
    <Stack>
      <KtCard title="Right now" description="Who is using each tablet and the time they have left. Tablets report as it changes.">
        <RightNow />
      </KtCard>
      <KtCard
        title="Temporary windows"
        description="Override every schedule for a while, for example no limit for a road trip. End it or move its end at any time."
      >
        <TempWindowPanel />
      </KtCard>
      <KtCard title="Time banks" description="Saved time each child can spend after a window's limit runs out.">
        <TimeBankPanel />
      </KtCard>
      <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
        <KtCard title="Requests for more time">
          <TimeRequests />
        </KtCard>
        <KtCard title="Chores to check">
          <ChoreChecks />
        </KtCard>
        <KtCard title="Server">
          <Text size="sm">Version {version.data?.server}</Text>
          <Text size="sm" c="dimmed">
            TLS mode: {version.data?.tls.mode}
          </Text>
        </KtCard>
        <KtCard title="Capabilities">
          <Text size="sm">
            {caps.data?.features?.length ?? 0} features tracked across {caps.data?.tiers?.length ?? 0} control tiers.
          </Text>
        </KtCard>
      </SimpleGrid>
    </Stack>
  );
}
