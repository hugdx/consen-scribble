import { useState } from 'react'
import { Button, Menu, MenuItem, MenuList, MenuPopover, MenuTrigger, Tooltip } from '@fluentui/react-components'
import { DatabaseRegular, WrenchRegular } from '@fluentui/react-icons'
import { GcDialog } from './GcDialog'
import { IndexLockDialog } from './IndexLockDialog'
import { KillProcessesDialog } from './KillProcessesDialog'
import { LostObjectsDialog } from './LostObjectsDialog'
import { ReflogDialog } from './ReflogDialog'
import type { RepoDialog } from './maintenanceText'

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
          <Menu>
            <MenuTrigger disableButtonEnhancement>
              <MenuItem icon={<WrenchRegular />}>Maintenance</MenuItem>
            </MenuTrigger>
            <MenuPopover>
              <MenuList>
                <MenuItem onClick={() => setDlg('gc')}>Compress database (gc)…</MenuItem>
                <MenuItem onClick={() => setDlg('indexLock')}>Delete index.lock…</MenuItem>
                <MenuItem onClick={() => setDlg('kill')}>Kill git processes…</MenuItem>
              </MenuList>
            </MenuPopover>
          </Menu>
          <MenuItem onClick={() => setDlg('lost')}>Recover lost objects…</MenuItem>
          <Tooltip content="Unreachable commits appear only with View › Reflog" relationship="description">
            <MenuItem onClick={() => setDlg('reflog')}>Reflog…</MenuItem>
          </Tooltip>
        </MenuList>
      </MenuPopover>
    </Menu>
    {dlg === 'gc' && <GcDialog onClose={close} />}
    {dlg === 'indexLock' && <IndexLockDialog onClose={close} onKill={() => setDlg('kill')} />}
    {dlg === 'lost' && <LostObjectsDialog onClose={close} />}
    {dlg === 'reflog' && <ReflogDialog onClose={close} />}
    {dlg === 'kill' && <KillProcessesDialog onClose={close} onLockFound={() => setDlg('indexLock')} />}
  </>
}
