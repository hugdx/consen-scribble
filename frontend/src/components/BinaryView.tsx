import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, type Blob, type FileChange } from '../api'
import { blobSides, isImagePath, type BlobRef, type DiffSource } from '../features/history/diffSides'
import { fmtSize } from '../features/history/FileTreePanel'
import { useRepo } from '../state/repo'

function mime(path: string): string {
  const ext = path.slice(path.lastIndexOf('.') + 1).toLowerCase()
  return `image/${ext === 'jpg' ? 'jpeg' : ext === 'ico' ? 'x-icon' : ext}`
}

function ImagePane({ title, blob, path }: { title: string; blob: Blob | null | undefined; path: string }) {
  const { t } = useTranslation()
  const [dim, setDim] = useState('')
  useEffect(() => setDim(''), [blob?.base64])
  let caption: string
  if (!blob?.exists) caption = t('common.none')
  else if (blob.tooLarge) caption = t('binary.tooLarge')
  else caption = dim ? `${fmtSize(blob.size)} · ${dim}` : fmtSize(blob.size)
  return (
    <div className="binary-pane">
      <div className="binary-pane-title">{title}</div>
      <div className="binary-checker">
        {blob?.exists && !blob.tooLarge && blob.base64 && (
          <img src={`data:${mime(path)};base64,${blob.base64}`} alt={`${title}: ${path}`}
               onLoad={e => setDim(`${e.currentTarget.naturalWidth}×${e.currentTarget.naturalHeight}`)} />
        )}
      </div>
      <div className="binary-caption muted">{caption}</div>
    </div>
  )
}

/** Before/after preview of an image, or a size summary for any other binary file. */
export function BinaryView({ source, file }: { source: DiffSource; file: FileChange }) {
  const { t } = useTranslation()
  const { revision } = useRepo()
  const image = isImagePath(file.path)
  const [sides, setSides] = useState<{ old: Blob | null; new: Blob | null } | null>(null)
  const [err, setErr] = useState('')
  const key = JSON.stringify([source, file.path, file.oldPath, file.state])
  useEffect(() => {
    let live = true
    setErr('')
    const { old, new: nw } = blobSides(source, file)
    const load = (r: BlobRef | null) => r ? api.getBlob(r.rev, r.path, image) : Promise.resolve(null)
    Promise.all([load(old), load(nw)])
      .then(([o, n]) => live && setSides({ old: o, new: n }))
      .catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [key, revision]) // eslint-disable-line react-hooks/exhaustive-deps

  if (err) return <div className="diff-empty">{err}</div>
  if (!sides) return <div className="diff-empty">{t('common.loading')}</div>
  if (image) {
    return (
      <div className="binary-image">
        <ImagePane title={t('binary.before')} blob={sides.old} path={file.oldPath && isImagePath(file.oldPath) ? file.oldPath : file.path} />
        <ImagePane title={t('binary.after')} blob={sides.new} path={file.path} />
      </div>
    )
  }
  const size = (b: Blob | null) => b?.exists ? fmtSize(b.size) : t('common.none')
  return <div className="diff-empty">{t('binary.summary', { path: file.path, oldSize: size(sides.old), newSize: size(sides.new) })}</div>
}
