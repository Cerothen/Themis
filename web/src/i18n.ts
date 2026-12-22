import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import en from './locales/en.json';

export const LANGUAGES = [
  { id: 'en', name: 'English' },
  { id: 'fr', name: 'Français' },
  { id: 'de', name: 'Deutsch' },
  { id: 'it', name: 'Italiano' },
] as const;

/** Marks a string as a translation key without translating it (for keys stored in config). */
export const tk = <K extends string>(key: K): K => key;

const loaders: Record<string, () => Promise<{ default: object }>> = {
  fr: () => import('./locales/fr.json'),
  de: () => import('./locales/de.json'),
  it: () => import('./locales/it.json'),
};

void i18n.use(initReactI18next).init({
  resources: { en: { translation: en } },
  lng: 'en',
  fallbackLng: 'en',
  interpolation: { escapeValue: false },
  returnNull: false,
});

/** Switches language, loading the catalogue on first use. Missing catalogues fall back to English. */
export async function setLanguage(lang: string): Promise<void> {
  const l = lang && lang in loaders ? lang : lang === 'en' ? 'en' : '';
  if (!l) return;
  if (l !== 'en' && !i18n.hasResourceBundle(l, 'translation')) {
    try {
      i18n.addResourceBundle(l, 'translation', (await loaders[l]()).default);
    } catch {
      return;
    }
  }
  await i18n.changeLanguage(l);
  document.documentElement.lang = l;
}

export default i18n;
