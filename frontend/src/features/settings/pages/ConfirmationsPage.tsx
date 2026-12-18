import { Button, Switch, Text } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { tk } from '../../../i18n'
import { ArrowResetRegular } from '@fluentui/react-icons'
import { CONFIRMATIONS } from '../../../state/confirmations'
import { setGlobalSettings, useSettingsLayers } from '../../../state/settings'
import { slug } from '../slug'

/** Settings › Confirmations: one switch per confirmation (global only). Locked ones stay on. */
export function ConfirmationsPage() {
  const { t } = useTranslation()
  const { global } = useSettingsLayers()
  const prefs = global.confirmations
  const groups = [...new Set(CONFIRMATIONS.map(c => c.group))]
  return <>
    <Text size={200} className="muted" block>{t('settings.confirmations.note')}</Text>
    {groups.map(g => <div key={g}>
      <Text as="h3" weight="semibold" size={400} block className="settings-h">{tk('confirmations.groups.' + slug(g), g)}</Text>
      {CONFIRMATIONS.filter(c => c.group === g).map(c => {
        const locked = c.lock === 'always'
        return (
          <div key={c.key} className="settings-field">
            <Switch label={tk('confirmations.' + c.key, c.label)} checked={locked || prefs[c.key] !== false} disabled={locked}
                    onChange={(_, d) => setGlobalSettings({ confirmations: { ...prefs, [c.key]: d.checked } })} />
            {locked && <Text size={200} className="muted">{t('settings.confirmations.alwaysAsked')}</Text>}
            {c.lock === 'dirty' && <Text size={200} className="muted">{t('settings.confirmations.dirtyAsked')}</Text>}
          </div>
        )
      })}
    </div>)}
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => setGlobalSettings({ confirmations: {} })}>{t('settings.confirmations.turnAllOn')}</Button>
    </div>
  </>
}
