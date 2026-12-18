import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Menu, MenuDivider, MenuItem, MenuList, MenuPopover, MenuTrigger } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { FlowConfig, FlowKind } from '../../api/types'
import { useRepo } from '../../state/repo'
import { scopedValue, type Scoped } from '../submodules/submoduleText'
import { FlowFinishDialog, FlowInitDialog, FlowStartDialog, type FlowTarget } from './FlowDialogs'
import { flowBranchOf, flowPrefix } from './flowText'

export interface FlowData { cfg: FlowConfig; branches: string[] }
export type FlowDialog = { t: 'init' } | { t: 'start'; kind: FlowKind } | { t: 'finish'; target: FlowTarget; pick: boolean }

const MAX_FINISH_ITEMS = 10

/** Per-repository git-flow settings and local branches, loaded when the Tools menu opens. */
export function useFlowData() {
  const { root, notify } = useRepo()
  const [data, setData] = useState<Scoped<FlowData> | null>(null)
  const current = useRef(root)
  useEffect(() => { current.current = root }, [root])
  const load = useCallback(() => {
    const r = root
    if (!r) return
    // A response that arrives after a repository switch is dropped.
    Promise.all([api.flowGetConfig(), api.listBranches()])
      .then(([cfg, bs]) => { if (current.current === r) setData({ root: r, value: { cfg, branches: bs.filter(b => !b.isRemote).map(b => b.name) } }) })
      .catch(e => { if (current.current === r) notify(errorMessage(e), 'error') })
  }, [root, notify])
  return { data: scopedValue(data, root, null), load }
}

/** Every local git-flow branch, the current one first. */
export function finishTargets(d: FlowData, current: string): FlowTarget[] {
  const all = d.branches.flatMap(b => { const t = flowBranchOf(b, d.cfg); return t ? [t] : [] })
  const label = (t: FlowTarget) => flowPrefix(d.cfg, t.kind) + t.name
  return [...all.filter(t => label(t) === current), ...all.filter(t => label(t) !== current)]
}

/** Tools › Git-flow submenu: the items only open dialogs (rendered by GitFlowDialogs, outside the popover). */
export function GitFlowSubmenu({ data, onPick }: { data: FlowData | null; onPick: (d: FlowDialog) => void }) {
  const { t } = useTranslation()
  const { status } = useRepo()
  const busy = !status || status.state !== 'normal'
  const targets = data ? finishTargets(data, status?.branch ?? '') : []
  const hint = busy ? t('gitflow.menu.busyHint') : undefined
  return (
    <Menu>
      <MenuTrigger disableButtonEnhancement><MenuItem>Git-flow{/* i18n-ignore: product name */}</MenuItem></MenuTrigger>
      <MenuPopover>
        <MenuList>
          {!data && <MenuItem disabled>{t('common.loading')}</MenuItem>}
          {data && !data.cfg.initialized && <MenuItem onClick={() => onPick({ t: 'init' })}>{t('gitflow.menu.init')}</MenuItem>}
          {data?.cfg.initialized && <>
            <MenuItem onClick={() => onPick({ t: 'start', kind: 'feature' })}>{t('gitflow.menu.start', { kind: 'feature' })}</MenuItem>
            <MenuItem onClick={() => onPick({ t: 'start', kind: 'release' })}>{t('gitflow.menu.start', { kind: 'release' })}</MenuItem>
            <MenuItem onClick={() => onPick({ t: 'start', kind: 'hotfix' })}>{t('gitflow.menu.start', { kind: 'hotfix' })}</MenuItem>
            {targets.length > 0 && <MenuDivider />}
            {targets.slice(0, MAX_FINISH_ITEMS).map(x => (
              <MenuItem key={x.kind + x.name} disabled={busy} title={hint} onClick={() => onPick({ t: 'finish', target: x, pick: false })}>{t('gitflow.menu.finish', { kind: x.kind, name: x.name })}</MenuItem>
            ))}
            {targets.length > MAX_FINISH_ITEMS && (
              <MenuItem disabled={busy} title={hint} onClick={() => onPick({ t: 'finish', target: targets[0], pick: true })}>{t('gitflow.menu.more')}</MenuItem>
            )}
          </>}
          {data && <><MenuDivider /><MenuItem onClick={() => onPick({ t: 'init' })}>{t('gitflow.menu.settings')}</MenuItem></>}
        </MenuList>
      </MenuPopover>
    </Menu>
  )
}

/** The dialog chosen in the submenu. */
export function GitFlowDialogs({ dlg, data, onClose }: { dlg: FlowDialog | null; data: FlowData | null; onClose: () => void }) {
  const { status } = useRepo()
  if (!dlg || !data) return null
  const cfg = data.cfg
  if (dlg.t === 'init') return <FlowInitDialog cfg={cfg} branches={data.branches} onClose={onClose} />
  if (dlg.t === 'start') return <FlowStartDialog kind={dlg.kind} cfg={cfg} onClose={onClose} />
  return <FlowFinishDialog cfg={cfg} choices={finishTargets(data, status?.branch ?? '')} initial={dlg.target} pick={dlg.pick} onClose={onClose} />
}
