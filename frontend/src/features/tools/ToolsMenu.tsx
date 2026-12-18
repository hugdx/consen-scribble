import { useState } from 'react'
import { Button, Menu, MenuDivider, MenuItem, MenuList, MenuPopover, MenuTrigger, Tooltip } from '@fluentui/react-components'
import { BranchCompareRegular, DocumentRegular, HistoryRegular, WrenchRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { runCommand } from '../../state/hotkeys'
import { useRepo } from '../../state/repo'
import { ApplyPatchDialog, PATCH_PATTERN } from '../patch/ApplyPatchDialog'
import { FormatPatchDialog } from '../patch/FormatPatchDialog'
import { ArchiveDialog } from '../history/FileTreeDialogs'
import { ViewPatchDialog } from '../patch/ViewPatchDialog'
import { BisectStartDialog } from '../bisect/BisectStartDialog'
import { LargeFilesDialog } from './LargeFilesDialog'
import { ObsoleteBranchesDialog } from './ObsoleteBranchesDialog'
import { TrackingBranchesDialog } from './TrackingBranchesDialog'
import { ImpactDialog } from '../stats/ImpactDialog'
import { ReleaseNotesDialog } from '../stats/ReleaseNotesDialog'
import { StatisticsDialog } from '../stats/StatisticsDialog'
import { GitFlowDialogs, GitFlowSubmenu, useFlowData, type FlowDialog } from '../gitflow/GitFlowMenu'
import { GourceDialog } from './GourceDialog'
import { useTranslation } from 'react-i18next'

/** Toolbar "Tools" menu (Git Extensions' Tools): patches, format-patch and archive of HEAD. */
export function ToolsMenu() {
  const { t } = useTranslation()
  const { notify, status } = useRepo()
  const [apply, setApply] = useState(false)
  const [format, setFormat] = useState(false)
  const [archive, setArchive] = useState(false)
  const [bisectStart, setBisectStart] = useState(false)
  const [branchTool, setBranchTool] = useState<'obsolete' | 'tracking' | 'large' | 'stats' | 'impact' | 'notes' | 'gource' | null>(null)
  const [flowDlg, setFlowDlg] = useState<FlowDialog | null>(null)
  const flow = useFlowData()
  const [viewPath, setViewPath] = useState<string | null>(null)

  const viewFile = async () => {
    try {
      const picked = await api.pickFiles(t('tools.menu.openPatchFile'), t('tools.menu.patchFiles'), PATCH_PATTERN)
      if (picked.length > 0) setViewPath(picked[0])
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  return <>
    <Menu onOpenChange={(_, d) => { if (d.open) flow.load() }}>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content={t('tools.menu.tools')} relationship="label">
          <Button appearance="subtle" icon={<WrenchRegular />} aria-label={t('tools.menu.tools')} />
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>
          <MenuItem icon={<HistoryRegular />} onClick={() => runCommand('outputHistory')}>{t('tools.menu.outputHistory')}</MenuItem>
          <MenuDivider />
          <MenuItem icon={<DocumentRegular />} onClick={() => setApply(true)}>{t('tools.menu.applyPatches')}</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => { void viewFile() }}>{t('tools.menu.viewPatchFile')}</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => setFormat(true)}>{t('tools.menu.formatPatches')}</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => setArchive(true)}>{t('tools.menu.archive')}</MenuItem>
          <MenuItem icon={<BranchCompareRegular />} disabled={!status || status.bisecting || status.state !== 'normal'}
                    onClick={() => setBisectStart(true)}>{t('tools.menu.startBisect')}</MenuItem>
          <MenuDivider />
          <MenuItem onClick={() => setBranchTool('obsolete')}>{t('tools.menu.obsolete')}</MenuItem>
          <MenuItem onClick={() => setBranchTool('tracking')}>{t('tools.menu.tracking')}</MenuItem>
          <MenuItem onClick={() => setBranchTool('large')}>{t('tools.menu.large')}</MenuItem>
          <MenuDivider />
          <MenuItem onClick={() => setBranchTool('stats')}>{t('tools.menu.stats')}</MenuItem>
          <MenuItem onClick={() => setBranchTool('impact')}>{t('tools.menu.impact')}</MenuItem>
          <MenuItem onClick={() => setBranchTool('notes')}>{t('tools.menu.notes')}</MenuItem>
          <MenuDivider />
          <MenuItem onClick={() => setBranchTool('gource')}>Gource…{/* i18n-ignore */}</MenuItem>
          <GitFlowSubmenu data={flow.data} onPick={setFlowDlg} />
        </MenuList>
      </MenuPopover>
    </Menu>
    {apply && <ApplyPatchDialog onClose={() => setApply(false)} />}
    {format && <FormatPatchDialog from="" to="HEAD" single label="HEAD" /* i18n-ignore */ onClose={() => setFormat(false)} />}
    {archive && <ArchiveDialog rev="HEAD" path="" onClose={() => setArchive(false)} />}
    {bisectStart && <BisectStartDialog bad="HEAD" good="" onClose={() => setBisectStart(false)} />}
    {branchTool === 'obsolete' && <ObsoleteBranchesDialog onClose={() => setBranchTool(null)} />}
    {branchTool === 'tracking' && <TrackingBranchesDialog onClose={() => setBranchTool(null)} />}
    {branchTool === 'large' && <LargeFilesDialog onClose={() => setBranchTool(null)} />}
    {branchTool === 'stats' && <StatisticsDialog onClose={() => setBranchTool(null)} />}
    {branchTool === 'impact' && <ImpactDialog onClose={() => setBranchTool(null)} />}
    {branchTool === 'notes' && <ReleaseNotesDialog onClose={() => setBranchTool(null)} />}
    {branchTool === 'gource' && <GourceDialog onClose={() => setBranchTool(null)} />}
    <GitFlowDialogs dlg={flowDlg} data={flow.data} onClose={() => setFlowDlg(null)} />
    {viewPath && <ViewPatchDialog source={{ kind: 'file', path: viewPath }} onClose={() => setViewPath(null)} />}
  </>
}
