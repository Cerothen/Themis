import { Alert, Button, Card, FileButton, Group, List, Modal, SimpleGrid, Stack, Text } from '@mantine/core';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { IconFileImport } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { entityDefs } from '../entities/define';
import { HelpTitle } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { useEditor } from '../kit/KtEditorStack';

type Done = Schemas['PolicyImported'];

/** What the import made, what it reused, and what the person still has to do. */
function Result({ r }: { r: Done }) {
  const { t } = useTranslation();
  const items = (list: Schemas['ImportedItem'][] | null) => (
    <List size="sm">{(list ?? []).map((x) => <List.Item key={x.kind + x.name}>{x.name} ({t(entityDefs.get(x.kind)?.one ?? 'e.policy.one')})</List.Item>)}</List>
  );
  return (
    <Stack>
      <Text>{t('pol.imported', { name: r.name })}</Text>
      {!!r.needPasswords?.length && <Alert color="yellow">{t('pol.needPasswords', { names: r.needPasswords.join(', ') })}</Alert>}
      {!!r.missingGames?.length && <Alert color="yellow">{t('pol.missingGames', { names: r.missingGames.join(', ') })}</Alert>}
      {!!r.created?.length && <div><Text size="sm" fw={600}>{t('pol.created')}</Text>{items(r.created)}</div>}
      {!!r.reused?.length && <div><Text size="sm" fw={600}>{t('pol.reused')}</Text>{items(r.reused)}</div>}
    </Stack>
  );
}

/** Starts a policy from a file or a starter template. */
export function PolicyImport() {
  const { t } = useTranslation();
  const can = useCan();
  const qc = useQueryClient();
  const ed = useEditor();
  const [open, setOpen] = useState(false);
  const templates = useQuery({ queryKey: ['templates'], enabled: open, queryFn: () => unwrap(api.GET('/api/v1/templates')) });
  const run = useMutation({
    mutationFn: (body: Schemas['PolicyImport']) => unwrap(api.POST('/api/v1/policies/import', { body })),
    onSuccess: () => void qc.invalidateQueries(),
  });
  if (!can('policies.edit')) return null;
  const close = () => { setOpen(false); run.reset(); };
  return (
    <>
      <Button variant="default" leftSection={<IconFileImport size={16} />} onClick={() => setOpen(true)}>{t('pol.import')}</Button>
      <Modal opened={open} onClose={close} title={<HelpTitle to={WINDOW_HELP.policyImport}>{t('pol.import')}</HelpTitle>} size="lg">
        {run.data ? (
          <Stack>
            <Result r={run.data} />
            <Group justify="flex-end">
              <Button variant="default" onClick={close}>{t('common.close')}</Button>
              <Button onClick={() => { const id = run.data.id; close(); ed.open('policy', id); }}>{t('pol.openIt')}</Button>
            </Group>
          </Stack>
        ) : (
          <Stack>
            <Text size="sm" c="dimmed">{t('pol.importHint')}</Text>
            {run.error && <Alert color="red">{errorText(run.error)}</Alert>}
            <div>
              <FileButton accept=".yaml,.yml" onChange={(f) => f && void f.text().then((document) => run.mutate({ document }))}>
                {(p) => <Button {...p} loading={run.isPending}>{t('pol.chooseFile')}</Button>}
              </FileButton>
            </div>
            <Text fw={600} size="sm">{t('pol.templates')}</Text>
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              {(templates.data ?? []).map((x) => (
                <Card key={x.id} withBorder padding="sm">
                  <Stack gap="xs" justify="space-between" h="100%">
                    <div><Text fw={600}>{x.name}</Text><Text size="sm" c="dimmed">{x.note}</Text></div>
                    <Button size="compact-sm" variant="light" disabled={run.isPending} onClick={() => run.mutate({ template: x.id })}>{t('pol.useTemplate')}</Button>
                  </Stack>
                </Card>
              ))}
            </SimpleGrid>
          </Stack>
        )}
      </Modal>
    </>
  );
}
