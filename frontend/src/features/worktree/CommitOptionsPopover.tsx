import { useEffect, useState } from 'react'
import {
  Badge, Button, Checkbox, Dropdown, Field, Input, Option, Popover, PopoverSurface, PopoverTrigger,
} from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { SettingsRegular } from '@fluentui/react-icons'

export interface CommitExtras { author: string; date: string; noVerify: boolean; gpgSign: string }
export const NO_EXTRAS: CommitExtras = { author: '', date: '', noVerify: false, gpgSign: '' }

export function CommitOptionsPopover({ value, onChange }: {
  value: CommitExtras; onChange: (v: CommitExtras) => void
}) {
  const { t } = useTranslation()
  const set = (patch: Partial<CommitExtras>) => onChange({ ...value, ...patch })
  const modified = (Object.keys(NO_EXTRAS) as (keyof CommitExtras)[]).some(k => value[k] !== NO_EXTRAS[k])
  // "Sign with key ID…" stays selected while its (still empty) key field is being typed.
  const [keyMode, setKeyMode] = useState(false)
  // Reset (or an external clear after commit) drops the key-ID mode too.
  useEffect(() => { if (value.gpgSign === '' && value === NO_EXTRAS) setKeyMode(false) }, [value])
  const mode = value.gpgSign === 'default' ? 'default' : value.gpgSign !== '' || keyMode ? 'key' : 'config'
  const modeLabel = t(`commit.options.gpg.${mode}`)

  return (
    <Popover positioning="above-start" trapFocus>
      <PopoverTrigger disableButtonEnhancement>
        <Button appearance="subtle" icon={<SettingsRegular />}>
          {t('commit.options.button')}{modified && <Badge size="extra-small" color="brand" style={{ marginLeft: 6 }} />}
        </Button>
      </PopoverTrigger>
      <PopoverSurface>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 8, width: 320 }}>
          <Field label={t('commit.options.author')}>
            <Input value={value.author} placeholder={t('commit.options.authorPlaceholder')} onChange={(_, d) => set({ author: d.value })} />
          </Field>
          <Field label={t('commit.options.date')} hint={t('commit.options.dateHint')}>
            <Input value={value.date} placeholder={t('commit.options.datePlaceholder')}
              onChange={(_, d) => set({ date: d.value })} />
          </Field>
          <Checkbox label={t('commit.options.noVerify')} checked={value.noVerify}
            onChange={(_, d) => set({ noVerify: d.checked === true })} />
          <Field label={t('commit.options.gpgSigning')}>
            <Dropdown value={modeLabel} selectedOptions={[mode]}
              onOptionSelect={(_, d) => {
                if (d.optionValue === 'config') { setKeyMode(false); set({ gpgSign: '' }) }
                else if (d.optionValue === 'default') { setKeyMode(false); set({ gpgSign: 'default' }) }
                else { setKeyMode(true); set({ gpgSign: value.gpgSign === 'default' ? '' : value.gpgSign }) }
              }}>
              <Option value="config">{t('commit.options.gpg.config')}</Option>
              <Option value="default">{t('commit.options.gpg.default')}</Option>
              <Option value="key">{t('commit.options.gpg.key')}</Option>
            </Dropdown>
          </Field>
          {mode === 'key' && (
            <Input value={value.gpgSign} placeholder={t('commit.options.keyId')} aria-label={t('commit.options.keyIdAria')}
              onChange={(_, d) => set({ gpgSign: d.value })} />
          )}
          <Button appearance="transparent" size="small" style={{ alignSelf: 'flex-start' }}
            onClick={() => { setKeyMode(false); onChange(NO_EXTRAS) }}>{t('commit.options.reset')}</Button>
        </div>
      </PopoverSurface>
    </Popover>
  )
}
