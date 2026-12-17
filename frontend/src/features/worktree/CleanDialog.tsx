import { useEffect, useState } from 'react'
import { Button, Checkbox, Field, Input, Radio, RadioGroup, Spinner, Text } from '@fluentui/react-components'
import { DeleteRegular } from '@fluentui/react-icons'
import { api, errorMessage, type CleanOptions } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useDontAskAgain } from '../../state/useConfirm'

type Mode = 'untracked' | 'ignoredToo' | 'onlyIgnored'

/** git clean with a preview: only the items listed are deleted, after a confirm step. */
export function CleanDialog({ onClose }: { onClose: () => void }) {
  const { run, notify } = useRepo()
  const [dirs, setDirs] = useState(false)
  const [mode, setMode] = useState<Mode>('untracked')
  const [scope, setScope] = useState('')
  // The flags that produced `items`, so Delete always uses a matching pair.
  const [preview, setPreview] = useState<{ flags: Omit<CleanOptions, 'paths'>; items: string[] } | null>(null)
  const [confirming, setConfirming] = useState(false)
  const [busy, setBusy] = useState(false)
  // 'cleanWorkingTree' is locked: always asked, so this renders no checkbox; commit() is a no-op kept for the day the lock changes.
  const dontAsk = useDontAskAgain('cleanWorkingTree')

  useEffect(() => {
    setPreview(null)
    const flags = { directories: dirs, ignoredToo: mode === 'ignoredToo', onlyIgnored: mode === 'onlyIgnored' }
    let stale = false
    const t = setTimeout(() => {
      api.cleanPreview({ ...flags, paths: scope ? [scope] : [] })
        .then(items => { if (!stale) setPreview({ flags, items }) })
        .catch(e => { if (!stale) { setPreview({ flags, items: [] }); notify(errorMessage(e), 'error') } })
    }, 300)
    return () => { stale = true; clearTimeout(t) }
  }, [dirs, mode, scope, notify])

  const n = preview?.items.length ?? 0
  const deleteAll = async () => {
    if (!preview) return
    dontAsk.commit()
    setBusy(true)
    const ok = await run(async () => { await api.clean({ ...preview.flags, paths: preview.items }); return true })
    setBusy(false)
    if (ok) { notify(`Removed ${n} item(s)`); onClose() } else setConfirming(false)
  }

  const actions = confirming ? (<>
    <Text className="clean-confirm">Delete {n} item(s) permanently? This cannot be undone.</Text>
    {dontAsk.checkbox}
    <span className="spacer" />
    <Button disabled={busy} onClick={() => setConfirming(false)}>Back</Button>
    <Button appearance="primary" className="branches-danger-btn" icon={<DeleteRegular />} disabled={busy}
            onClick={() => void deleteAll()}>Delete</Button></>) : (<>
    <Button onClick={onClose}>Cancel</Button>
    <Button appearance="primary" className="branches-danger-btn" disabled={n === 0}
            onClick={() => setConfirming(true)}>Clean {n} item(s)…</Button></>)

  return (
    <Dialog wide title="Clean working directory" onClose={busy ? () => {} : onClose} actions={actions}>
      <Checkbox label="Remove untracked directories (-d)" checked={dirs} disabled={confirming}
                onChange={(_, d) => setDirs(!!d.checked)} />
      <RadioGroup value={mode} disabled={confirming} onChange={(_, d) => setMode(d.value as Mode)}>
        <Radio value="untracked" label="Untracked files only" />
        <Radio value="ignoredToo" label="Untracked and ignored files (-x)" />
        <Radio value="onlyIgnored" label="Only ignored files (-X)" />
      </RadioGroup>
      <Field label="Limit to path (optional)">
        <Input value={scope} disabled={confirming} onChange={(_, d) => setScope(d.value)} />
      </Field>
      {preview === null ? <Spinner size="tiny" label="Loading preview…" />
        : <Text size={200}>{n === 0 ? 'Nothing to clean' : `${n} item(s) will be deleted`}</Text>}
      {n > 0 && <div className="clean-list mono">{preview?.items.map(p => <div key={p}>{p}</div>)}</div>}
    </Dialog>
  )
}
