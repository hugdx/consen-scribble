import { memo, useState, useSyncExternalStore, type ReactElement } from 'react'
import { avatarColorIndex, avatarImageVisible, avatarInitials, avatarSrc } from './avatarModel'
import { useIntegrations } from './integrationsStore'
import './avatar.css'

let epoch = 0
const listeners = new Set<() => void>()
const subscribe = (cb: () => void) => { listeners.add(cb); return () => { listeners.delete(cb) } }

/** Makes every mounted avatar ask again (after the cache was cleared). */
export function bumpAvatarEpoch(): void {
  epoch++
  listeners.forEach(l => l())
}

/**
 * A round author picture: initials on a lane colour, with the image over it when the provider has one.
 * It makes no binding call: the provider comes from the integrations store and the image from the local middleware.
 * A missing image (404) is normal and silently leaves the initials.
 */
export const Avatar = memo(function Avatar({ name, email, px }: { name: string; email: string; px: 16 | 48 }): ReactElement | null {
  const prefs = useIntegrations()?.avatars
  const version = useSyncExternalStore(subscribe, () => epoch)
  const [failed, setFailed] = useState('')
  const provider = prefs?.provider ?? 'off'
  if (provider === 'off') return null
  const src = avatarSrc(provider, email, px, provider === 'custom' ? prefs?.customUrl ?? '' : '', version)
  return (
    <span className={`avatar avatar-${px}`} aria-hidden="true"
          style={{ width: px, height: px, background: `var(--lane-${avatarColorIndex(email)})` }}>
      {avatarInitials(name, email)}
      {avatarImageVisible(src, failed) && <img src={src} alt="" loading="lazy" onError={() => setFailed(src)} />}
    </span>
  )
})
