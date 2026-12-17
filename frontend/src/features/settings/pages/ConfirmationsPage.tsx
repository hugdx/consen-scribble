import { Button, Switch, Text } from '@fluentui/react-components'
import { ArrowResetRegular } from '@fluentui/react-icons'
import { CONFIRMATIONS } from '../../../state/confirmations'
import { setGlobalSettings, useSettingsLayers } from '../../../state/settings'

/** Settings › Confirmations: one switch per confirmation (global only). Locked ones stay on. */
export function ConfirmationsPage() {
  const { global } = useSettingsLayers()
  const prefs = global.confirmations
  const groups = [...new Set(CONFIRMATIONS.map(c => c.group))]
  return <>
    <Text size={200} className="muted" block>
      Switch a confirmation off to run that action without asking. Actions that lose data no git command can bring back are always asked.
    </Text>
    {groups.map(g => <div key={g}>
      <Text as="h3" weight="semibold" size={400} block className="settings-h">{g}</Text>
      {CONFIRMATIONS.filter(c => c.group === g).map(c => {
        const locked = c.lock === 'always'
        return (
          <div key={c.key} className="settings-field">
            <Switch label={c.label} checked={locked || prefs[c.key] !== false} disabled={locked}
                    onChange={(_, d) => setGlobalSettings({ confirmations: { ...prefs, [c.key]: d.checked } })} />
            {locked && <Text size={200} className="muted">Always asked: the data cannot be recovered</Text>}
            {c.lock === 'dirty' && <Text size={200} className="muted">Still asked when there are uncommitted changes</Text>}
          </div>
        )
      })}
    </div>)}
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => setGlobalSettings({ confirmations: {} })}>Turn all on</Button>
    </div>
  </>
}
