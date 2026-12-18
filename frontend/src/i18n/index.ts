import i18next from 'i18next'
import { initReactI18next } from 'react-i18next'
import en from './en.json'
import vi from './vi.json'
import type { AppLanguage } from './language'

/** The one i18next instance (react-i18next's `useTranslation` reads it). Catalogues are bundled: no network, no plugins. */
export const i18n = i18next

function applyDocumentLanguage(lang: AppLanguage) {
  document.documentElement.lang = lang
}

/** Starts i18next in `lang`. Call once, after the settings are read and before the first render. */
export async function initI18n(lang: AppLanguage): Promise<void> {
  if (i18n.isInitialized) {
    await i18n.changeLanguage(lang)
  } else {
    await i18n.use(initReactI18next).init({
      resources: { en: { translation: en }, vi: { translation: vi } },
      lng: lang,
      fallbackLng: 'en',
      interpolation: { escapeValue: false },
    })
  }
  applyDocumentLanguage(lang)
}

/** Switches the UI language at once and sets <html lang>. */
export function setAppLanguage(lang: AppLanguage): void {
  applyDocumentLanguage(lang)
  if (i18n.language !== lang) void i18n.changeLanguage(lang)
}

type LooseT = (key: string, options: Record<string, unknown>) => string

/**
 * Translates a key built at run time (a catalogue id such as a hotkey id). `fallback` is shown when the
 * key is missing from the catalogue, so pure modules keep their English labels.
 */
export function tk(key: string, fallback: string, params?: Record<string, unknown>): string {
  return (i18n.t as unknown as LooseT).call(i18n, key, { defaultValue: fallback, ...params })
}
