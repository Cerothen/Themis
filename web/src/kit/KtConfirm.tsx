import { Button, Code, Group, List, Modal, Stack, Text, TextInput } from '@mantine/core';
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

export interface ConfirmOptions {
  title: string;
  body?: ReactNode;
  /** Things the action also touches, e.g. what links to a deleted item. */
  list?: { id: string; label: string }[];
  listTitle?: string;
  confirmLabel?: string;
  /** What saying no means, when "Cancel" would leave that open. */
  cancelLabel?: string;
  danger?: boolean;
  /** The person must type this to confirm (force delete PIN, ERASE, folder name). */
  typed?: string;
  typedLabel?: string;
}

type Ask = (o: ConfirmOptions) => Promise<boolean>;
const Ctx = createContext<Ask>(() => Promise.resolve(false));

/** Promise-based confirmation dialogs. Every delete goes through one. */
export function ConfirmProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [state, setState] = useState<{ o: ConfirmOptions; done: (v: boolean) => void } | null>(null);
  const [typed, setTyped] = useState('');
  const ask = useCallback<Ask>(
    (o) =>
      new Promise((resolve) => {
        setTyped('');
        setState({ o, done: resolve });
      }),
    [],
  );
  const close = (v: boolean) => {
    state?.done(v);
    setState(null);
  };
  const o = state?.o;
  return (
    <Ctx.Provider value={ask}>
      {children}
      <Modal opened={!!state} onClose={() => close(false)} title={o?.title} centered zIndex={1000}>
        <Stack>
          {o?.body && <Text size="sm">{o.body}</Text>}
          {o?.list && o.list.length > 0 && (
            <div>
              <Text size="sm" fw={600} mb={4}>
                {o.listTitle ?? t('confirm.alsoAffects')}
              </Text>
              <List size="sm" spacing={2}>
                {o.list.map((x) => (
                  <List.Item key={x.id}>{x.label}</List.Item>
                ))}
              </List>
            </div>
          )}
          {o?.typed && (
            <TextInput
              label={
                <>
                  {o.typedLabel ?? t('confirm.typeToConfirm')} <Code>{o.typed}</Code>
                </>
              }
              value={typed}
              onChange={(e) => setTyped(e.currentTarget.value)}
              data-autofocus
            />
          )}
          <Group justify="flex-end">
            <Button variant="default" onClick={() => close(false)}>
              {o?.cancelLabel ?? t('common.cancel')}
            </Button>
            <Button color={o?.danger ? 'red' : undefined} disabled={!!o?.typed && typed !== o.typed} onClick={() => close(true)}>
              {o?.confirmLabel ?? t('common.confirm')}
            </Button>
          </Group>
        </Stack>
      </Modal>
    </Ctx.Provider>
  );
}

export const useConfirm = () => useContext(Ctx);
