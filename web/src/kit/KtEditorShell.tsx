import { ActionIcon, Alert, Button, Group, ScrollArea, Text, Title } from '@mantine/core';
import { IconArrowLeft, IconX } from '@tabler/icons-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useMe } from '../api/hooks';
import { useEditLock } from '../lib/useEditLock';
import { showOption } from '../lib/findOption';
import { useFormat } from '../lib/format';
import { HelpLink, HelpTopic } from '../help/help';
import { editorHelp } from '../help/topics';
import { useConfirm } from './KtConfirm';
import { EditorTab } from './KtFormState';
import classes from './KtEditorShell.module.css';
import { EditorCrumbs, useEditorLevel } from './KtEditorStack';

export interface EditorShellProps {
  /** Entity kind for the lock, e.g. child, policy. */
  kind: string;
  /** null: new item, no lock needed. */
  id: string | null;
  title: string;
  /** Help about this very item, where a tab has none of its own. */
  help?: string;
  dirty: boolean;
  saving?: boolean;
  onSave: () => void;
  onClose: () => void;
  /** Disable save, e.g. validation errors. */
  canSave?: boolean;
  /** False: the person may only look, so no lock is asked for. */
  mayEdit?: boolean;
  /** Receives readOnly: true when somebody else holds the lock or it expired. */
  children: (readOnly: boolean) => ReactNode;
  extraFooter?: ReactNode;
}

/** Fixed header and footer around a scrolling body, with the edit lock and the unsaved-changes guard. */
export function KtEditorShell(p: EditorShellProps) {
  const { t } = useTranslation();
  const confirm = useConfirm();
  const fmt = useFormat();
  const isAdmin = useMe().data?.isAdmin;
  const lvl = useEditorLevel();
  const lock = useEditLock(p.kind, p.mayEdit === false ? null : p.id, p.dirty);
  const [tab, setTab] = useState<string>();
  const help = editorHelp(p.kind, tab, p.help);
  useEffect(() => lvl?.setTitle(p.title), [lvl, p.title]);

  const body = useRef<HTMLDivElement>(null);
  const wanted = lvl?.wanted;
  useEffect(() => (wanted ? showOption(() => body.current, wanted) : undefined), [wanted]);

  const close = () => (lvl ? lvl.close() : p.onClose());
  const guard = lvl?.setGuard;
  useEffect(() => {
    if (!p.dirty) return;
    guard?.(() => confirm({ title: t('editor.discardTitle'), body: t('editor.discardBody'), confirmLabel: t('editor.discard'), danger: true }));
    return () => guard?.(null);
    // Only when dirtiness changes: the level object is new on every render.
  }, [p.dirty]);
  useEffect(() => {
    if (!p.dirty) return;
    const f = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', f);
    return () => window.removeEventListener('beforeunload', f);
  }, [p.dirty]);

  return (
    <>
      <Group justify="space-between" wrap="nowrap" p="sm" style={{ borderBottom: '1px solid var(--mantine-color-default-border)' }}>
        <Group gap="xs" wrap="nowrap" style={{ minWidth: 0 }}>
          {lvl && lvl.depth > 0 && (
            <ActionIcon variant="subtle" onClick={close} aria-label={t('common.back')}>
              <IconArrowLeft size={18} />
            </ActionIcon>
          )}
          <div style={{ minWidth: 0 }}>
            {lvl && <EditorCrumbs titles={lvl.titles} />}
            <Title order={4} lineClamp={1}>{p.title}</Title>
          </div>
        </Group>
        <Group gap={4} wrap="nowrap">
          <HelpLink to={help} icon />
          <ActionIcon variant="subtle" onClick={close} aria-label={t('common.close')}>
            <IconX size={18} />
          </ActionIcon>
        </Group>
      </Group>

      {lock.state === 'locked' && (
        <Alert color="yellow" m="sm" title={t('editor.lockedTitle')}>
          {t('editor.lockedBy', { name: lock.info?.userName ?? '?', until: lock.info ? fmt.time(lock.info.expiresAt) : '' })}
          {isAdmin && (
            <Button size="compact-sm" ml="sm" variant="light" onClick={lock.takeOver}>
              {t('editor.takeOver')}
            </Button>
          )}
        </Alert>
      )}
      {lock.state === 'expired' && (
        <Alert color="orange" m="sm" title={t('editor.expiredTitle')}>
          <Text size="sm">{t('editor.expiredBody')}</Text>
          <Group mt="xs">
            <Button size="compact-sm" onClick={lock.reacquire}>{t('editor.reacquire')}</Button>
            <Button size="compact-sm" variant="default" onClick={p.onClose}>{t('editor.dismiss')}</Button>
          </Group>
        </Alert>
      )}

      <ScrollArea style={{ flex: 1 }} p="md" type="auto">
        <div ref={body} className={classes.body}><HelpTopic value={help}><EditorTab value={setTab}>{p.children(lock.readOnly)}</EditorTab></HelpTopic></div>
      </ScrollArea>

      <Group justify="space-between" p="sm" style={{ borderTop: '1px solid var(--mantine-color-default-border)' }}>
        <div>{p.extraFooter}</div>
        <Group>
          <Button variant="default" onClick={close}>{t('common.cancel')}</Button>
          <Button onClick={p.onSave} loading={p.saving} disabled={lock.readOnly || !p.dirty || p.canSave === false}>
            {t('common.save')}
          </Button>
        </Group>
      </Group>
    </>
  );
}
