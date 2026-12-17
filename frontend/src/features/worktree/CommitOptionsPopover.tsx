import { useEffect, useState } from 'react'
import {
  Badge, Button, Checkbox, Dropdown, Field, Input, Option, Popover, PopoverSurface, PopoverTrigger,
} from '@fluentui/react-components'
import { SettingsRegular } from '@fluentui/react-icons'

export interface CommitExtras { author: string; date: string; noVerify: boolean; gpgSign: string }
export const NO_EXTRAS: CommitExtras = { author: '', date: '', noVerify: false, gpgSign: '' }

const GPG_CONFIG = 'Use git config (commit.gpgsign)'
const GPG_DEFAULT = 'Sign with default key'
const GPG_KEY = 'Sign with key ID…'

export function CommitOptionsPopover({ value, onChange }: {
  value: CommitExtras; onChange: (v: CommitExtras) => void
}) {
  const set = (patch: Partial<CommitExtras>) => onChange({ ...value, ...patch })
  const modified = (Object.keys(NO_EXTRAS) as (keyof CommitExtras)[]).some(k => value[k] !== NO_EXTRAS[k])
  // "Sign with key ID…" stays selected while its (still empty) key field is being typed.
  const [keyMode, setKeyMode] = useState(false)
  // Reset (or an external clear after commit) drops the key-ID mode too.
  useEffect(() => { if (value.gpgSign === '' && value === NO_EXTRAS) setKeyMode(false) }, [value])
  const mode = value.gpgSign === 'default' ? 'default' : value.gpgSign !== '' || keyMode ? 'key' : 'config'
  const modeLabel = mode === 'default' ? GPG_DEFAULT : mode === 'key' ? GPG_KEY : GPG_CONFIG

  return (
    <Popover positioning="above-start" trapFocus>
      <PopoverTrigger disableButtonEnhancement>
        <Button appearance="subtle" icon={<SettingsRegular />}>
          Options{modified && <Badge size="extra-small" color="brand" style={{ marginLeft: 6 }} />}
        </Button>
      </PopoverTrigger>
      <PopoverSurface>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 8, width: 320 }}>
          <Field label="Author">
            <Input value={value.author} placeholder="Name <email>" onChange={(_, d) => set({ author: d.value })} />
          </Field>
          <Field label="Date" hint="Sets the author date">
            <Input value={value.date} placeholder='e.g. 2026-12-17 14:30 or "yesterday"'
              onChange={(_, d) => set({ date: d.value })} />
          </Field>
          <Checkbox label="Skip hooks (--no-verify)" checked={value.noVerify}
            onChange={(_, d) => set({ noVerify: d.checked === true })} />
          <Field label="GPG signing">
            <Dropdown value={modeLabel} selectedOptions={[mode]}
              onOptionSelect={(_, d) => {
                if (d.optionValue === 'config') { setKeyMode(false); set({ gpgSign: '' }) }
                else if (d.optionValue === 'default') { setKeyMode(false); set({ gpgSign: 'default' }) }
                else { setKeyMode(true); set({ gpgSign: value.gpgSign === 'default' ? '' : value.gpgSign }) }
              }}>
              <Option value="config">{GPG_CONFIG}</Option>
              <Option value="default">{GPG_DEFAULT}</Option>
              <Option value="key">{GPG_KEY}</Option>
            </Dropdown>
          </Field>
          {mode === 'key' && (
            <Input value={value.gpgSign} placeholder="Key ID" aria-label="GPG key ID"
              onChange={(_, d) => set({ gpgSign: d.value })} />
          )}
          <Button appearance="transparent" size="small" style={{ alignSelf: 'flex-start' }}
            onClick={() => { setKeyMode(false); onChange(NO_EXTRAS) }}>Reset</Button>
        </div>
      </PopoverSurface>
    </Popover>
  )
}
