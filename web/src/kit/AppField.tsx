import { Autocomplete, Text, type AutocompleteProps, type ComboboxItem } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';

type Known = Schemas['DevicesCatalogApp'];

/** A Windows program that is known by its folder stands for everything in it. */
export const wholeFolder = (id: string) => /[\\/]\*$/.test(id);
export const nameOf = (a: Known) => (a.label || a.package) + (wholeFolder(a.package) ? ' *' : '');

/** Software seen on the devices, of one system or of all. */
export const useKnownApps = (os?: string) => useQuery({ queryKey: ['apps', os ?? ''], queryFn: () => unwrap(api.GET('/api/v1/apps', { params: { query: { os: os as 'android' | undefined } } })) }).data ?? [];

/** The id of a program: known ones are found by name or by id, anything else can be typed in. */
export function AppField({ known, taken, value, ...rest }: { known: Known[]; /** Ids not to offer, in lower case. */ taken?: Set<string>; value: string } & Omit<AutocompleteProps, 'data' | 'value'>) {
  const { t } = useTranslation();
  const byId = new Map(known.map((a) => [a.package.toLowerCase(), a]));
  return (
    <Autocomplete
      placeholder={t('f.searchApps')} value={value} limit={60} maxDropdownHeight={320} {...rest}
      data={known.filter((a) => a.package.toLowerCase() === value.toLowerCase() || !taken?.has(a.package.toLowerCase())).map((a) => a.package)}
      filter={({ options, search, limit }) => {
        const q = search.trim().toLowerCase();
        const hit = (id: string) => id.toLowerCase().includes(q) || !!byId.get(id.toLowerCase())?.label.toLowerCase().includes(q);
        // With a finished choice in the field, opening the list shows everything again.
        return (options as ComboboxItem[]).filter((o) => !q || byId.has(q) || hit(o.value)).slice(0, limit);
      }}
      renderOption={({ option }) => {
        const a = byId.get(option.value.toLowerCase());
        return <div><Text size="sm">{a ? nameOf(a) : option.value}</Text><Text size="xs" c="dimmed" style={{ wordBreak: 'break-all' }}>{option.value}</Text></div>;
      }} />
  );
}
