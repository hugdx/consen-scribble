import { Badge, Button, Dropdown, Field, Option, Switch, Text } from '@fluentui/react-components'
import { ArrowResetRegular } from '@fluentui/react-icons'
import { useTranslation } from 'react-i18next'
import type { LogOrder } from '../../../api'
import { DEFAULT_SETTINGS, setGlobalSettings, useResolvedTheme, useSettingsLayers, type Settings } from '../../../state/settings'
import { GRAPH_COLORS, SURFACE, contrastRatio, graphColors, type GraphColorKey } from '../../../state/themePalette'
import { useSettingField } from '../useSettingField'

const COLOR_ROWS: GraphColorKey[] = [...Array.from({ length: 8 }, (_, i) => `lane${i}` as GraphColorKey), 'branch', 'remote', 'tag', 'other']
const COLOR_LABELS = {
  branch: 'settings.graph.colorBranch', remote: 'settings.graph.colorRemote', tag: 'settings.graph.colorTag', other: 'settings.graph.colorOther',
} as const

const ORDERS = [
  { labelKey: 'settings.graph.orderDefault', value: 'default' },
  { labelKey: 'settings.graph.orderCommitDate', value: '' },
  { labelKey: 'settings.graph.orderAuthorDate', value: 'author-date' },
  { labelKey: 'settings.graph.orderTopo', value: 'topo' },
] as const satisfies readonly { labelKey: string; value: LogOrder }[]
// 'date' is the same order as ''.
const orderValue = (o: LogOrder): LogOrder => (o === 'date' ? '' : o)

type BoolKey = 'graphShowRemotes' | 'graphShowTags' | 'graphShowStashes' | 'graphShowReflog' | 'graphShowNotes'
  | 'graphFirstParent' | 'graphSimplifyByDecoration' | 'graphHighlightOwn' | 'graphGrayNonRelatives'

const SWITCHES = [
  { key: 'graphShowRemotes', labelKey: 'settings.graph.showRemotes' },
  { key: 'graphShowTags', labelKey: 'settings.graph.showTags' },
  { key: 'graphShowStashes', labelKey: 'settings.graph.showStashes' },
  { key: 'graphShowReflog', labelKey: 'settings.graph.showReflog' },
  { key: 'graphShowNotes', labelKey: 'settings.graph.showNotes' },
  { key: 'graphFirstParent', labelKey: 'settings.graph.firstParent' },
  { key: 'graphSimplifyByDecoration', labelKey: 'settings.graph.simplify' },
  { key: 'graphHighlightOwn', labelKey: 'settings.graph.highlightOwn' },
  { key: 'graphGrayNonRelatives', labelKey: 'settings.graph.grayNonRelatives' },
] as const satisfies readonly { key: BoolKey; labelKey: string }[]

const KEYS: (keyof Settings)[] = ['graphColors', 'graphOrder', ...SWITCHES.map(s => s.key)]

function SwitchField({ k, label }: { k: BoolKey; label: string }) {
  const f = useSettingField(k, 'global')
  return <div className="settings-field"><Switch label={label} checked={f.value} onChange={(_, d) => f.set(d.checked)} /></div>
}

/** Settings > Revision graph: lane and ref colours of the active theme, sort order and the View options (global settings). */
export function GraphPage() {
  const { t } = useTranslation()
  const theme = useResolvedTheme()
  const { global } = useSettingsLayers()
  const order = useSettingField('graphOrder', 'global')
  const overrides = global.graphColors
  const colors = graphColors(theme, overrides)
  const setColor = (key: GraphColorKey, value: string) =>
    setGlobalSettings({ graphColors: { ...overrides, [theme]: { ...overrides[theme], [key]: value } } })
  const resetColors = () => {
    const { [theme]: _dropped, ...rest } = overrides
    setGlobalSettings({ graphColors: rest })
  }
  const overridden = Object.keys(overrides[theme] ?? {}).length > 0
  const orderLabelKey = ORDERS.find(o => o.value === orderValue(order.value))?.labelKey
  const colorLabel = (key: GraphColorKey) => (key.startsWith('lane') ? t('settings.graph.lane', { n: Number(key.slice(4)) + 1 }) : t(COLOR_LABELS[key as keyof typeof COLOR_LABELS]))
  return <>
    <Text as="h3" weight="semibold" size={400} block>{t('settings.graph.colours')}</Text>
    <Text size={200} className="muted" block>
      {t('settings.graph.coloursNote', { theme: t(theme === 'dark' ? 'settings.graph.themeDark' : 'settings.graph.themeLight') })}
    </Text>
    <div className="graph-colors">
      {COLOR_ROWS.map(key => {
        const c = colors[key]
        return (
          <div key={key} className="graph-color-row">
            <input type="color" value={c} aria-label={colorLabel(key)} onChange={e => setColor(key, e.target.value)} />
            <Text>{colorLabel(key)}</Text>
            <Text size={200} className="muted">{c}</Text>
            {contrastRatio(c, SURFACE[theme]) < 3 && <Badge appearance="tint" color="warning" size="small">{t('settings.graph.lowContrast')}</Badge>}
            {c.toLowerCase() !== GRAPH_COLORS[theme][key] && <Text size={200} className="muted">{t('settings.graph.changed')}</Text>}
          </div>
        )
      })}
    </div>
    <div>
      <Button icon={<ArrowResetRegular />} disabled={!overridden} onClick={resetColors}>{t('settings.graph.resetColours')}</Button>
    </div>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.graph.order')}</Text>
    <Field label={t('settings.graph.sortOrder')}>
      <Dropdown value={orderLabelKey ? t(orderLabelKey) : ''} selectedOptions={[orderValue(order.value)]}
                onOptionSelect={(_, d) => d.optionValue !== undefined && order.set(d.optionValue as LogOrder)}>
        {ORDERS.map(o => <Option key={o.labelKey} value={o.value} text={t(o.labelKey)}>{t(o.labelKey)}</Option>)}
      </Dropdown>
    </Field>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.graph.view')}</Text>
    {SWITCHES.map(s => <SwitchField key={s.key} k={s.key} label={t(s.labelKey)} />)}
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => {
        const patch: Record<string, unknown> = {}
        for (const k of KEYS) patch[k] = DEFAULT_SETTINGS[k]
        setGlobalSettings(patch as Partial<Settings>)
      }}>{t('settings.restoreDefaults')}</Button>
    </div>
  </>
}
