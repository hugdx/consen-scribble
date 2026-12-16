import { Button } from '@fluentui/react-components'
import { Dialog } from '../../components/Dialog'
import { GLOBAL_HOTKEYS, LOCAL_HOTKEYS } from '../../state/hotkeys'
import './settings.css'

const isMac = /Mac/i.test(navigator.platform)
const show = (k: string) => (isMac ? k.replace(/Ctrl\+/g, '⌘').replace(/Alt\+/g, '⌥').replace(/Shift\+/g, '⇧') : k)

/** All keyboard shortcuts, grouped (Git Extensions' default keys). */
export function ShortcutsList() {
  const groups = new Map<string, [string, string][]>()
  for (const h of GLOBAL_HOTKEYS) {
    if (!groups.has(h.group)) groups.set(h.group, [])
    groups.get(h.group)!.push([h.keys, h.label])
  }
  for (const g of LOCAL_HOTKEYS) groups.set(g.group, g.items)
  return (
    <div className="shortcuts">
      {[...groups].map(([g, items]) => (
        <section key={g} className="shortcuts-group">
          <h4>{g}</h4>
          <table><tbody>
            {items.map(([k, label]) => (
              <tr key={k + label}><td className="shortcuts-keys">{k.split(' / ').map((x, i) => <span key={i}>{i > 0 && ' / '}<kbd>{show(x)}</kbd></span>)}</td><td>{label}</td></tr>
            ))}
          </tbody></table>
        </section>
      ))}
    </div>
  )
}

export function ShortcutsDialog({ onClose }: { onClose: () => void }) {
  return (
    <Dialog title="Keyboard shortcuts" xwide onClose={onClose} actions={<Button appearance="primary" onClick={onClose}>Close</Button>}>
      <ShortcutsList />
    </Dialog>
  )
}
