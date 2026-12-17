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

/** Toolbar "Tools" menu (Git Extensions' Tools): patches, format-patch and archive of HEAD. */
export function ToolsMenu() {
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
      const picked = await api.pickFiles('Open patch file', 'Patch files', PATCH_PATTERN)
      if (picked.length > 0) setViewPath(picked[0])
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  return <>
    <Menu onOpenChange={(_, d) => { if (d.open) flow.load() }}>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content="Tools" relationship="label">
          <Button appearance="subtle" icon={<WrenchRegular />} aria-label="Tools" />
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>
          <MenuItem icon={<HistoryRegular />} onClick={() => runCommand('outputHistory')}>Output history…</MenuItem>
          <MenuDivider />
          <MenuItem icon={<DocumentRegular />} onClick={() => setApply(true)}>Apply patches…</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => { void viewFile() }}>View patch file…</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => setFormat(true)}>Format patches…</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => setArchive(true)}>Archive…</MenuItem>
          <MenuItem icon={<BranchCompareRegular />} disabled={!status || status.bisecting || status.state !== 'normal'}
                    onClick={() => setBisectStart(true)}>Start bisect…</MenuItem>
          <MenuDivider />
          <MenuItem onClick={() => setBranchTool('obsolete')}>Delete obsolete branches…</MenuItem>
          <MenuItem onClick={() => setBranchTool('tracking')}>Create local tracking branches…</MenuItem>
          <MenuItem onClick={() => setBranchTool('large')}>Find large files…</MenuItem>
          <MenuDivider />
          <MenuItem onClick={() => setBranchTool('stats')}>Statistics…</MenuItem>
          <MenuItem onClick={() => setBranchTool('impact')}>Impact graph…</MenuItem>
          <MenuItem onClick={() => setBranchTool('notes')}>Release notes…</MenuItem>
          <MenuDivider />
          <MenuItem onClick={() => setBranchTool('gource')}>Gource…</MenuItem>
          <GitFlowSubmenu data={flow.data} onPick={setFlowDlg} />
        </MenuList>
      </MenuPopover>
    </Menu>
    {apply && <ApplyPatchDialog onClose={() => setApply(false)} />}
    {format && <FormatPatchDialog from="" to="HEAD" single label="HEAD" onClose={() => setFormat(false)} />}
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
