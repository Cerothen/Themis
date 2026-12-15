import { Stack, Text } from '@mantine/core';
import { useVersion } from '../api/hooks';
import { KtCommandBlock, KtField } from '../kit';

export function ServerInfo() {
  const { data } = useVersion();
  return (
    <Stack>
      <KtField label="Server version">{<Text size="sm">{data?.server}</Text>}</KtField>
      <KtField label="Commit">{<Text size="sm">{data?.commit}</Text>}</KtField>
      <KtField label="TLS mode" description="Set with listen.tls in the server config file.">
        <Text size="sm">{data?.tls.mode}</Text>
      </KtField>
      {data?.tls.caFingerprint && (
        <KtField label="CA fingerprint" description="Tablets pin this when they trust the self-signed certificate.">
          <div style={{ maxWidth: 360 }}>
            <KtCommandBlock command={data.tls.caFingerprint} />
          </div>
        </KtField>
      )}
    </Stack>
  );
}
