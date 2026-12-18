import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Caption1, Text, Title2 } from '@fluentui/react-components'
import { CopyRegular } from '@fluentui/react-icons'
import { api, type AppInfo } from '../../api'
import { UpdatePanel } from '../updates/UpdatePanel'
import { i18n } from '../../i18n'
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

type RowId = 'version' | 'commit' | 'buildDate' | 'platform' | 'go' | 'git'

/** "About" page of the Settings dialog. */
export function AboutPanel() {
  const { t } = useTranslation()
  const info = useAppInfo()
  const [gitVersion, setGitVersion] = useState('')
  const [gitMissing, setGitMissing] = useState(false)
  const [copied, setCopied] = useState(false)
  useEffect(() => { api.gitVersion().then(setGitVersion).catch(() => setGitMissing(true)) }, [])

  // `tr` is the language of the text: the screen uses the UI language, the copied text English.
  const rowsFor = (tr: typeof t): [RowId, string][] => info ? [
    ['version', info.version],
    ['commit', info.commit || '—'],
    ['buildDate', info.buildDate ? formatDate(info.buildDate) : '—'],
    ['platform', info.platform],
    ['go', info.goVersion],
    ['git', gitMissing ? tr('about.gitNotFound') : gitVersion.replace(/^git version /, '') || '…'],
  ] : []
  const rows = rowsFor(t)
  // Go and Git are product names. The copied text is for bug reports, so its labels stay English.
  const rowLabel = (id: RowId, tr: typeof t) => (id === 'go' ? 'Go' : id === 'git' ? 'Git' : tr(`about.rows.${id}`)) // i18n-ignore
  const enT = i18n.getFixedT('en')
  const appName = info?.name ?? 'Consen - Scribble' // i18n-ignore: product name
  const copyText = info ? `${info.name}\n` + rowsFor(enT).map(([k, v]) => `${rowLabel(k, enT)}: ${v}`).join('\n') : ''

  return (
    <div>
      <div className="about">
        <img className="about-logo" src={logo} alt="" draggable={false} />
        <div className="about-text">
          <Title2>{appName}</Title2>
          {info && <Text className="about-version">{t('about.version', { version: info.version })}</Text>}
          <Caption1 className="muted">{info?.description}</Caption1>
        </div>
      </div>
      {info && (
        <dl className="about-grid">
          {rows.map(([k, v]) => <div key={k}><dt>{rowLabel(k, t)}</dt><dd>{v}</dd></div>)}
        </dl>
      )}
      <Button icon={<CopyRegular />} disabled={!info}
              onClick={() => navigator.clipboard.writeText(copyText).then(() => setCopied(true), () => {})}>
        {copied ? t('about.copied') : t('about.copyInfo')}
      </Button>
      <UpdatePanel />
    </div>
  )
}
