import { useEffect, useState } from 'react'
import { Button, Caption1, Text, Title2, Tooltip } from '@fluentui/react-components'
import { CopyRegular, InfoRegular } from '@fluentui/react-icons'
import { api, type AppInfo } from '../../api'
import { Dialog } from '../../components/Dialog'
import logo from '../../assets/logo.png'
import './about.css'

/** Cached: build info never changes while the app runs. */
let infoPromise: Promise<AppInfo> | null = null
export function useAppInfo(): AppInfo | null {
  const [info, setInfo] = useState<AppInfo | null>(null)
  useEffect(() => {
    infoPromise ??= api.appInfo()
    infoPromise.then(setInfo).catch(() => { infoPromise = null })
  }, [])
  return info
}

function formatDate(iso: string): string {
  const d = new Date(iso)
  return isNaN(d.getTime()) ? iso : d.toLocaleString()
}

export function AboutDialog({ onClose }: { onClose: () => void }) {
  const info = useAppInfo()
  const [gitVersion, setGitVersion] = useState('')
  useEffect(() => { api.gitVersion().then(setGitVersion).catch(() => setGitVersion('not found')) }, [])

  const rows: [string, string][] = info ? [
    ['Version', info.version],
    ['Commit', info.commit || '—'],
    ['Build date', info.buildDate ? formatDate(info.buildDate) : '—'],
    ['Platform', info.platform],
    ['Go', info.goVersion],
    ['Git', gitVersion.replace(/^git version /, '') || '…'],
  ] : []
  const copyText = info ? `${info.name}\n` + rows.map(([k, v]) => `${k}: ${v}`).join('\n') : ''

  return (
    <Dialog title="About" onClose={onClose} actions={<>
      <Button className="nowrap" icon={<CopyRegular />} disabled={!info} onClick={() => navigator.clipboard.writeText(copyText)}>Copy info</Button>
      <Button appearance="primary" onClick={onClose}>Close</Button>
    </>}>
      <div className="about">
        <img className="about-logo" src={logo} alt="" draggable={false} />
        <div className="about-text">
          <Title2>{info?.name ?? 'Consen - Scribble'}</Title2>
          {info && <Text className="about-version">Version {info.version}</Text>}
          <Caption1 className="muted">{info?.description}</Caption1>
        </div>
      </div>
      {info && (
        <dl className="about-grid">
          {rows.map(([k, v]) => <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}
        </dl>
      )}
    </Dialog>
  )
}

/** Toolbar / welcome-screen button that opens the About dialog. */
export function AboutButton() {
  const [open, setOpen] = useState(false)
  return <>
    <Tooltip content="About Consen - Scribble" relationship="label">
      <Button appearance="subtle" icon={<InfoRegular />} onClick={() => setOpen(true)} />
    </Tooltip>
    {open && <AboutDialog onClose={() => setOpen(false)} />}
  </>
}
