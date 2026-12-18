import { useEffect, useState } from 'react'
import { Button, Caption1, Text, Title2 } from '@fluentui/react-components'
import { CopyRegular } from '@fluentui/react-icons'
import { api, type AppInfo } from '../../api'
import { UpdatePanel } from '../updates/UpdatePanel'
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

/** "About" page of the Settings dialog. */
export function AboutPanel() {
  const info = useAppInfo()
  const [gitVersion, setGitVersion] = useState('')
  const [copied, setCopied] = useState(false)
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
    <div>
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
      <Button icon={<CopyRegular />} disabled={!info}
              onClick={() => navigator.clipboard.writeText(copyText).then(() => setCopied(true), () => {})}>
        {copied ? 'Copied' : 'Copy info'}
      </Button>
      <UpdatePanel />
    </div>
  )
}
