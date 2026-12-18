import { useEffect, useRef, useState } from 'react'
import {
  Button, Field, Input, Menu, MenuItem, MenuList, MenuPopover, MenuTrigger, Spinner, Switch, Text, Textarea,
} from '@fluentui/react-components'
import { AddRegular, ArrowDownRegular, ArrowUpRegular, ChevronDownRegular, DeleteRegular, EditRegular } from '@fluentui/react-icons'
import { useTranslation } from 'react-i18next'
import { api, errorMessage } from '../../../api'
import type { LinkRule, TextSegment } from '../../../api/types'
import { Dialog } from '../../../components/Dialog'
import { enterToSubmit } from '../../../components/textEntry'
import { useRepo } from '../../../state/repo'
import { useSettingsLayers } from '../../../state/settings'
import { ConfirmDialog } from '../../history/FileTreeDialogs'
import { SegmentsView } from '../../hosting/LinkedText'
import { bumpRevisionLinks, saveIntegrations, useIntegrations, useIntegrationsFailed, useRepoIntegrations } from '../../hosting/integrationsStore'
import {
  LINK_PRESETS, adoptSaved, moveRule, previewKey, removeRule, uniqueRuleName, upsertRule,
} from '../../hosting/linkRuleForm'
import { useReportBusy, useReportDirty } from '../settingsBusy'
import type { Scope } from '../useSettingField'
import '../../hosting/hosting.css'

/** Add or edit one rule. Go checks the pattern and the address when the rules are saved or tested. */
function RuleDialog({ initial, onOk, onClose }: { initial: LinkRule; onOk: (r: LinkRule) => void; onClose: () => void }) {
  const { t } = useTranslation()
  const [r, setR] = useState(initial)
  const ready = r.name.trim() !== '' && r.pattern !== '' && r.url.trim() !== ''
  const ok = () => { if (ready) { onOk({ ...r, name: r.name.trim(), url: r.url.trim() }); onClose() } }
  return (
    <Dialog title={initial.name ? t('settings.revisionLinks.editRule') : t('settings.revisionLinks.addRule')} ignoreBackdropClick onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!ready} onClick={ok}>{t('common.ok')}</Button>
    </>}>
      <div className="hosting-form" onKeyDown={enterToSubmit(ok)}>
        <Field label={t('settings.revisionLinks.name')}><Input value={r.name} onChange={(_, d) => setR({ ...r, name: d.value })} /></Field>
        <Field label={t('settings.revisionLinks.pattern')} hint={t('settings.revisionLinks.patternHint')}>
          <Input value={r.pattern} onChange={(_, d) => setR({ ...r, pattern: d.value })} />
        </Field>
        <Field label={t('settings.revisionLinks.urlTemplate')} hint={t('settings.revisionLinks.urlTemplateHint')}>
          <Input value={r.url} onChange={(_, d) => setR({ ...r, url: d.value })} />
        </Field>
        <Switch label={t('settings.revisionLinks.enabled')} checked={r.enabled} onChange={(_, d) => setR({ ...r, enabled: d.checked })} />
      </div>
    </Dialog>
  )
}

/** Settings › Revision links: rules that turn text such as #123 or ABC-12 in a commit message into links. */
export function RevisionLinksPage({ scope }: { scope: Scope }) {
  const { t } = useTranslation()
  const { readOnly: fileReadOnly, root } = useSettingsLayers()
  const { notify } = useRepo()
  const integrations = useIntegrations()
  const { data: repoData, loading: repoLoading, reload: reloadRepo } = useRepoIntegrations()
  const integrationsFailed = useIntegrationsFailed()
  const repoScope = scope === 'repo' && !!root

  // The saved rules of the shown scope; null while they are not loaded (or the file is damaged).
  const saved: LinkRule[] | null = repoScope ? (repoData?.integrations.revisionLinks ?? null) : (integrations?.revisionLinks ?? null)
  const readOnly = fileReadOnly || (repoScope && (repoData?.readOnly ?? true))
  const savedJson = saved === null ? null : JSON.stringify(saved)

  const [rows, setRows] = useState<LinkRule[]>([])
  const [editing, setEditing] = useState<{ index: number | null; rule: LinkRule } | null>(null)
  const [removing, setRemoving] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useReportBusy(busy)

  // Saves are serialised by a synchronous guard and always start from the latest snapshots.
  const latest = useRef({ integrations, repoData, root })
  latest.current = { integrations, repoData, root }
  const saving = useRef(false)
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])

  // A new saved copy, or another scope or repository, replaces the draft.
  const scopeKey = `${repoScope ? 'repo' : 'global'}|${repoScope ? root : ''}`
  // A moved saved copy never overwrites unsaved edits (adoptSaved).
  const prev = useRef<{ savedJson: string | null; scopeKey: string } | null>(null)
  const rowsRef = useRef(rows)
  rowsRef.current = rows
  useEffect(() => {
    const p = prev.current
    prev.current = { savedJson, scopeKey }
    const next = adoptSaved(rowsRef.current, p ? p.savedJson : null, savedJson, !p || p.scopeKey !== scopeKey)
    if (next) { setRows(next); setError('') }
  }, [savedJson, scopeKey])
  const dirty = savedJson !== null && JSON.stringify(rows) !== savedJson
  useReportDirty(dirty)
  const locked = readOnly || busy || saved === null

  const save = async () => {
    const cur = latest.current
    if (locked || !dirty || saving.current) return
    saving.current = true
    setBusy(true); setError('')
    try {
      if (repoScope) {
        // Another repository could have been opened while the page was shown: never write this draft to it.
        if (!cur.repoData || cur.repoData.root !== cur.root) throw new Error(t('settings.repoSettingsNotLoaded'))
        await api.saveRepoIntegrations(cur.repoData.root, { ...cur.repoData.integrations, revisionLinks: rows })
        reloadRepo()
      } else {
        if (!cur.integrations) throw new Error(t('settings.revisionLinks.integrationsNotLoaded'))
        await saveIntegrations({ ...cur.integrations, revisionLinks: rows })
      }
      bumpRevisionLinks()
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
    } finally {
      saving.current = false
      if (alive.current) setBusy(false)
    }
  }
  const revert = () => { if (savedJson !== null) { setRows(JSON.parse(savedJson) as LinkRule[]); setError('') } }
  const addPreset = (i: number) => {
    const p = LINK_PRESETS[i].rule
    setRows(rs => upsertRule(rs, null, { ...p, name: uniqueRuleName(rs, p.name) }))
  }

  // Test box: Go matches the draft rules against the sample, 300 ms after the last change.
  const [sample, setSample] = useState('Fix #123 and PROJ-45 (see #7)')
  const [preview, setPreview] = useState<{ key: string; segs: TextSegment[]; error: string } | null>(null)
  const key = previewKey(rows, sample)
  useEffect(() => {
    let alive = true
    const t = setTimeout(() => {
      api.testRevisionLinks(rows, sample)
        .then(segs => { if (alive) setPreview({ key, segs: segs ?? [], error: '' }) })
        .catch(e => { if (alive) setPreview({ key, segs: [], error: errorMessage(e) }) })
    }, 300)
    return () => { alive = false; clearTimeout(t) }
    // key covers rows and sample
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])
  const shown = preview // the previous answer stays until the new one arrives, so typing does not make the layout jump
  const open = (url: string) => { api.openUrl(url).catch(e => notify(errorMessage(e), 'error')) }

  return (
    <div className="hosting-page">
      {readOnly && <Text className="settings-error" size={200}>{t('settings.revisionLinks.readOnly')}</Text>}
      <Text as="h3" weight="semibold" size={400} block>{t('settings.revisionLinks.title')}</Text>
      <Text size={200} className="muted" block>
        {t('settings.revisionLinks.note')}
        {repoScope ? ' ' + t('settings.revisionLinks.repoOnly') : ''}
      </Text>
      {saved === null && (repoScope ? repoLoading : !integrationsFailed) && <Spinner size="tiny" label={t('common.loading')} />}
      {saved === null && (repoScope ? !repoLoading : integrationsFailed) && <Text className="muted">{repoScope ? t('settings.revisionLinks.repoUnreadable') : t('settings.revisionLinks.unreadable')}</Text>}
      {saved !== null && <>
        {rows.length === 0 && <Text className="muted">{t('settings.revisionLinks.none')}</Text>}
        {rows.length > 0 && (
          <table className="hosting-table">
            <thead><tr><th align="left">{t('settings.revisionLinks.name')}</th><th align="left">{t('settings.revisionLinks.pattern')}</th><th align="left">{t('settings.revisionLinks.url')}</th><th align="left">{t('settings.revisionLinks.on')}</th><th /></tr></thead>
            <tbody>
              {rows.map((r, i) => (
                <tr key={i}>
                  <td className="rev-rules-name">{r.name}</td>
                  <td><div className="rev-rules-cell" title={r.pattern}>{r.pattern}</div></td>
                  <td><div className="rev-rules-cell" title={r.url}>{r.url}</div></td>
                  <td><Switch aria-label={t('settings.revisionLinks.enable', { name: r.name })} checked={r.enabled} disabled={locked}
                              onChange={(_, d) => setRows(rs => upsertRule(rs, i, { ...r, enabled: d.checked }))} /></td>
                  <td className="hosting-actions">
                    <Button size="small" appearance="subtle" icon={<EditRegular />} disabled={locked} onClick={() => setEditing({ index: i, rule: r })}>{t('settings.revisionLinks.edit')}</Button>
                    <Button size="small" appearance="subtle" icon={<ArrowUpRegular />} aria-label={t('settings.revisionLinks.moveUp')} disabled={locked || i === 0} onClick={() => setRows(rs => moveRule(rs, i, -1))} />
                    <Button size="small" appearance="subtle" icon={<ArrowDownRegular />} aria-label={t('settings.revisionLinks.moveDown')} disabled={locked || i === rows.length - 1} onClick={() => setRows(rs => moveRule(rs, i, 1))} />
                    <Button size="small" appearance="subtle" icon={<DeleteRegular />} disabled={locked} onClick={() => setRemoving(i)}>{t('settings.remove')}</Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <div className="settings-field">
          <Button icon={<AddRegular />} disabled={locked}
                  onClick={() => setEditing({ index: null, rule: { name: '', pattern: '', url: '', enabled: true } })}>{t('settings.revisionLinks.add')}</Button>
          <Menu>
            <MenuTrigger disableButtonEnhancement>
              <Button icon={<ChevronDownRegular />} iconPosition="after" disabled={locked}>{t('settings.revisionLinks.addPreset')}</Button>
            </MenuTrigger>
            <MenuPopover><MenuList>
              {LINK_PRESETS.map((p, i) => <MenuItem key={p.label} onClick={() => addPreset(i)}>{p.label}</MenuItem>)}
            </MenuList></MenuPopover>
          </Menu>
          <Button appearance="primary" disabled={locked || !dirty} onClick={() => void save()}>{busy ? <Spinner size="extra-tiny" /> : t('common.save')}</Button>
          <Button disabled={locked || !dirty} onClick={revert}>{t('settings.revert')}</Button>
        </div>
        {error && <Text className="settings-error" block>{error}</Text>}

        <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.revisionLinks.test')}</Text>
        <Field label={t('settings.revisionLinks.sample')} hint={t('settings.revisionLinks.sampleHint')}>
          <Textarea rows={3} resize="vertical" value={sample} onChange={(_, d) => setSample(d.value)} />
        </Field>
        <div className="rev-preview" aria-label={t('settings.revisionLinks.preview')}>
          {shown && !shown.error && shown.segs.length > 0 ? <SegmentsView segs={shown.segs} onOpen={open} /> : sample}
        </div>
        {shown?.error && <Text className="settings-error" block>{shown.error}</Text>}
      </>}

      {editing && <RuleDialog key={editing.index ?? 'new'} initial={editing.rule} onClose={() => setEditing(null)}
                              onOk={r => setRows(rs => upsertRule(rs, editing.index, r))} />}
      {removing !== null && rows[removing] && (
        <ConfirmDialog title={t('settings.revisionLinks.removeTitle')} text={t('settings.revisionLinks.removeText', { name: rows[removing].name })}
                       okLabel={t('settings.remove')} danger
                       onOk={() => setRows(rs => removeRule(rs, removing))} onClose={() => setRemoving(null)} />
      )}
    </div>
  )
}
