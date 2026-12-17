import { Badge, Button, Dropdown, Field, Option, Switch, Text } from '@fluentui/react-components'
import { ArrowResetRegular } from '@fluentui/react-icons'
import type { LogOrder } from '../../../api'
import { DEFAULT_SETTINGS, setGlobalSettings, useResolvedTheme, useSettingsLayers, type Settings } from '../../../state/settings'
import { GRAPH_COLORS, SURFACE, contrastRatio, graphColors, type GraphColorKey } from '../../../state/themePalette'
import { useSettingField } from '../useSettingField'

const COLOR_ROWS: { key: GraphColorKey; label: string }[] = [
  ...Array.from({ length: 8 }, (_, i) => ({ key: `lane${i}` as GraphColorKey, label: `Lane ${i + 1}` })),
  { key: 'branch', label: 'Local branch' },
  { key: 'remote', label: 'Remote branch' },
  { key: 'tag', label: 'Tag' },
  { key: 'other', label: 'Other refs' },
]

const ORDERS: { label: string; value: LogOrder }[] = [
  { label: 'Git default', value: 'default' },
  { label: 'Commit date', value: '' },
  { label: 'Author date', value: 'author-date' },
  { label: 'Topological', value: 'topo' },
]
// 'date' is the same order as ''.
const orderValue = (o: LogOrder): LogOrder => (o === 'date' ? '' : o)

type BoolKey = 'graphShowRemotes' | 'graphShowTags' | 'graphShowStashes' | 'graphShowReflog' | 'graphShowNotes'
  | 'graphFirstParent' | 'graphSimplifyByDecoration' | 'graphHighlightOwn' | 'graphGrayNonRelatives'

const SWITCHES: { key: BoolKey; label: string }[] = [
  { key: 'graphShowRemotes', label: 'Show remote branches' },
  { key: 'graphShowTags', label: 'Show tags' },
  { key: 'graphShowStashes', label: 'Show stashes' },
  { key: 'graphShowReflog', label: 'Show reflog (unreachable commits in gray)' },
  { key: 'graphShowNotes', label: 'Show git notes' },
  { key: 'graphFirstParent', label: 'First parent only' },
  { key: 'graphSimplifyByDecoration', label: 'Simplify by decoration' },
  { key: 'graphHighlightOwn', label: 'Highlight my commits' },
  { key: 'graphGrayNonRelatives', label: 'Gray out non-relatives of the selected commit' },
]

const KEYS: (keyof Settings)[] = ['graphColors', 'graphOrder', ...SWITCHES.map(s => s.key)]

function SwitchField({ k, label }: { k: BoolKey; label: string }) {
  const f = useSettingField(k, 'global')
  return <div className="settings-field"><Switch label={label} checked={f.value} onChange={(_, d) => f.set(d.checked)} /></div>
}

/** Settings > Revision graph: lane and ref colours of the active theme, sort order and the View options (global settings). */
export function GraphPage() {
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
  return <>
    <Text as="h3" weight="semibold" size={400} block>Colours</Text>
    <Text size={200} className="muted" block>
      Colours of the {theme} theme. Each theme keeps its own set; the other one is edited after switching themes.
      Colours under 3:1 contrast with the background are hard to see.
    </Text>
    <div className="graph-colors">
      {COLOR_ROWS.map(r => {
        const c = colors[r.key]
        return (
          <div key={r.key} className="graph-color-row">
            <input type="color" value={c} aria-label={r.label} onChange={e => setColor(r.key, e.target.value)} />
            <Text>{r.label}</Text>
            <Text size={200} className="muted">{c}</Text>
            {contrastRatio(c, SURFACE[theme]) < 3 && <Badge appearance="tint" color="warning" size="small">Low contrast</Badge>}
            {c.toLowerCase() !== GRAPH_COLORS[theme][r.key] && <Text size={200} className="muted">changed</Text>}
          </div>
        )
      })}
    </div>
    <div>
      <Button icon={<ArrowResetRegular />} disabled={!overridden} onClick={resetColors}>Reset colours</Button>
    </div>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Order</Text>
    <Field label="Sort order">
      <Dropdown value={ORDERS.find(o => o.value === orderValue(order.value))?.label ?? ''} selectedOptions={[orderValue(order.value)]}
                onOptionSelect={(_, d) => d.optionValue !== undefined && order.set(d.optionValue as LogOrder)}>
        {ORDERS.map(o => <Option key={o.label} value={o.value} text={o.label}>{o.label}</Option>)}
      </Dropdown>
    </Field>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">View</Text>
    {SWITCHES.map(s => <SwitchField key={s.key} k={s.key} label={s.label} />)}
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => {
        const patch: Record<string, unknown> = {}
        for (const k of KEYS) patch[k] = DEFAULT_SETTINGS[k]
        setGlobalSettings(patch as Partial<Settings>)
      }}>Restore defaults</Button>
    </div>
  </>
}
