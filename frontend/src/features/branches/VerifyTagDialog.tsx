import { useEffect, useState } from 'react'
import { Button, MessageBar, MessageBarBody, Spinner } from '@fluentui/react-components'
import { api, errorMessage, type TagVerification } from '../../api'
import { Dialog } from '../../components/Dialog'
import './branches.css'

/**
 * Runs `git tag -v` on open. `valid: false` only means git exited non-zero (unsigned or missing tag,
 * bad signature, gpg not installed...), so it is worded "Not verified" and git's output is always shown.
 * Read-only, so the dialog may be closed while it runs; the late result is dropped.
 */
export function VerifyTagDialog({ tag, onClose }: { tag: string; onClose: () => void }) {
  const [result, setResult] = useState<TagVerification | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    api.verifyTag(tag)
      .then(r => { if (alive) setResult(r) })
      .catch(e => { if (alive) setError(errorMessage(e)) })
    return () => { alive = false }
  }, [tag])

  return (
    <Dialog title={`Verify signature of ${tag}`} wide onClose={onClose}
      actions={<Button appearance="primary" onClick={onClose}>Close</Button>}>
      {!result && !error && <Spinner size="small" label="Verifying…" />}
      {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      {result && (
        <>
          <MessageBar intent={result.valid ? 'success' : 'warning'}>
            <MessageBarBody>{result.valid ? 'Good signature' : 'Not verified'}</MessageBarBody>
          </MessageBar>
          {result.output.trim() !== '' && <pre className="verify-output">{result.output}</pre>}
        </>)}
    </Dialog>
  )
}
