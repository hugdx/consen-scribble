import { useState } from 'react'
import { Button, Menu, MenuItem, MenuList, MenuPopover, MenuTrigger, Tooltip } from '@fluentui/react-components'
import { BranchCompareRegular, DocumentRegular, WrenchRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { useRepo } from '../../state/repo'
import { ApplyPatchDialog, PATCH_PATTERN } from '../patch/ApplyPatchDialog'
import { FormatPatchDialog } from '../patch/FormatPatchDialog'
import { ArchiveDialog } from '../history/FileTreeDialogs'
import { ViewPatchDialog } from '../patch/ViewPatchDialog'
import { BisectStartDialog } from '../bisect/BisectStartDialog'

/** Toolbar "Tools" menu (Git Extensions' Tools): patches, format-patch and archive of HEAD. */
export function ToolsMenu() {
  const { notify, status } = useRepo()
  const [apply, setApply] = useState(false)
  const [format, setFormat] = useState(false)
  const [archive, setArchive] = useState(false)
  const [bisectStart, setBisectStart] = useState(false)
  const [viewPath, setViewPath] = useState<string | null>(null)

  const viewFile = async () => {
    try {
      const picked = await api.pickFiles('Open patch file', 'Patch files', PATCH_PATTERN)
      if (picked.length > 0) setViewPath(picked[0])
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  return <>
    <Menu>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content="Tools" relationship="label">
          <Button appearance="subtle" icon={<WrenchRegular />} aria-label="Tools" />
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>
          <MenuItem icon={<DocumentRegular />} onClick={() => setApply(true)}>Apply patches…</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => { void viewFile() }}>View patch file…</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => setFormat(true)}>Format patches…</MenuItem>
          <MenuItem icon={<DocumentRegular />} onClick={() => setArchive(true)}>Archive…</MenuItem>
          <MenuItem icon={<BranchCompareRegular />} disabled={!status || status.bisecting || status.state !== 'normal'}
                    onClick={() => setBisectStart(true)}>Start bisect…</MenuItem>
        </MenuList>
      </MenuPopover>
    </Menu>
    {apply && <ApplyPatchDialog onClose={() => setApply(false)} />}
    {format && <FormatPatchDialog from="" to="HEAD" single label="HEAD" onClose={() => setFormat(false)} />}
    {archive && <ArchiveDialog rev="HEAD" path="" onClose={() => setArchive(false)} />}
    {bisectStart && <BisectStartDialog bad="HEAD" good="" onClose={() => setBisectStart(false)} />}
    {viewPath && <ViewPatchDialog source={{ kind: 'file', path: viewPath }} onClose={() => setViewPath(null)} />}
  </>
}
