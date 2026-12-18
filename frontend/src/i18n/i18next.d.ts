import 'i18next'
import type en from './en.json'

// `t('missing.key')` is a compile error: the keys are those of en.json (the source language).
declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: { translation: typeof en }
  }
}
