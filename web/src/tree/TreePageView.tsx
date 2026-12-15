import { Stack, Tabs, Text } from '@mantine/core';
import { KtCard, KtField, KtSection } from '../kit';
import type { TreeItem, TreePage } from './types';
import { allowed } from './index';

function ItemView({ item }: { item: TreeItem }) {
  if (item.kind === 'info') {
    return <KtField label={item.label} description={item.description} feature={item.feature} />;
  }
  const C = item.component;
  return <C />;
}

/** Renders a tree page: tabs, then cards, then sections, then items. */
export function TreePageView({
  page,
  role,
  tab,
  onTab,
}: {
  page: TreePage;
  role: string | undefined;
  tab: string | undefined;
  onTab: (id: string) => void;
}) {
  if (page.special) {
    const Special = page.special;
    return <Special />;
  }
  const tabs = (page.tabs ?? []).filter((t) => allowed(role, t.role));
  if (tabs.length === 0) return <Text c="dimmed">Nothing here for your role.</Text>;
  const active = tabs.find((t) => t.id === tab)?.id ?? tabs[0].id;
  return (
    <Tabs value={active} onChange={(v) => v && onTab(v)} keepMounted={false}>
      <Tabs.List mb="md">
        {tabs.map((t) => (
          <Tabs.Tab key={t.id} value={t.id}>
            {t.label}
          </Tabs.Tab>
        ))}
      </Tabs.List>
      {tabs.map((t) => (
        <Tabs.Panel key={t.id} value={t.id}>
          <Stack gap="lg">
            {t.cards.map((c) => (
              <KtCard key={c.id} title={c.label} description={c.description}>
                {c.sections.map((s) => (
                  <KtSection key={s.id} title={s.label}>
                    {s.items
                      .filter((i) => allowed(role, i.role))
                      .map((i) => (
                        <ItemView key={i.id} item={i} />
                      ))}
                  </KtSection>
                ))}
              </KtCard>
            ))}
          </Stack>
        </Tabs.Panel>
      ))}
    </Tabs>
  );
}
