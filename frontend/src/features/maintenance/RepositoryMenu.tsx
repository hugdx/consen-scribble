import { useState } from 'react'
import { Button, Menu, MenuDivider, MenuItem, MenuList, MenuPopover, MenuTrigger, Tooltip } from '@fluentui/react-components'
import { DatabaseRegular, WrenchRegular } from '@fluentui/react-icons'
import { GcDialog } from './GcDialog'
import { IndexLockDialog } from './IndexLockDialog'
import { KillProcessesDialog } from './KillProcessesDialog'
import { LostObjectsDialog } from './LostObjectsDialog'
import { ReflogDialog } from './ReflogDialog'
import { RepoFileDialog } from '../repofiles/RepoFileDialog'
import { repoFileTitle } from '../repofiles/repoFileText'
import type { RepoFileKind } from '../../api/types'
import type { RepoDialog } from './maintenanceText'

const FILE_KINDS: RepoFileKind[] = ['gitignore', 'exclude', 'gitattributes', 'mailmap', 'config']

/** Toolbar "Repository" menu (ruling 19). Tasks 7, 8 and 14 add their items and dialogs to the same switch. */
export function RepositoryMenu() {
  const [dlg, setDlg] = useState<RepoDialog | null>(null)
  const close = () => setDlg(null)
  return <>
    <Menu>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content="Repository" relationship="label">
          <Button appearance="subtle" icon={<DatabaseRegular />} aria-label="Repository" />
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>
          {FILE_KINDS.map(k => <MenuItem key={k} onClick={() => setDlg({ file: k })}>Edit {repoFileTitle(k)}…</MenuItem>)}
          <MenuDivider />
          <MenuItem onClick={() => setDlg('reflog')}>Reflog…</MenuItem>
          <Menu>
            <MenuTrigger disableButtonEnhancement>
              <MenuItem icon={<WrenchRegular />}>Maintenance</MenuItem>
            </MenuTrigger>
            <MenuPopover>
              <MenuList>
                <MenuItem onClick={() => setDlg('gc')}>Compress database (gc)…</MenuItem>
                <MenuItem onClick={() => setDlg('lost')}>Recover lost objects…</MenuItem>
                <MenuItem onClick={() => setDlg('indexLock')}>Delete index.lock…</MenuItem>
                <MenuItem onClick={() => setDlg('kill')}>Kill git processes…</MenuItem>
              </MenuList>
            </MenuPopover>
          </Menu>
        </MenuList>
      </MenuPopover>
    </Menu>
    {dlg === 'gc' && <GcDialog onClose={close} />}
    {dlg === 'indexLock' && <IndexLockDialog onClose={close} onKill={() => setDlg('kill')} />}
    {dlg === 'lost' && <LostObjectsDialog onClose={close} />}
    {dlg === 'reflog' && <ReflogDialog onClose={close} />}
    {typeof dlg === 'object' && dlg !== null && <RepoFileDialog kind={dlg.file} onClose={close} />}
    {dlg === 'kill' && <KillProcessesDialog onClose={close} onLockFound={() => setDlg('indexLock')} />}
  </>
}
