import { memo, useState, type ReactElement } from 'react'
import { avatarColorIndex, avatarInitials, avatarSrc } from './avatarModel'
import { useIntegrations } from './integrationsStore'

/**
 * A round author picture: initials on a lane colour, with the image over it when the provider has one.
 * It makes no binding call: the provider comes from the integrations store and the image from the local middleware.
 * A missing image (404) is normal and silently leaves the initials.
 */
export const Avatar = memo(function Avatar({ name, email, px }: { name: string; email: string; px: 16 | 48 }): ReactElement | null {
  const provider = useIntegrations()?.avatars.provider ?? 'off'
  const [failed, setFailed] = useState('')
  if (provider === 'off') return null
  const src = avatarSrc(provider, email, px)
  return (
    <span className={`avatar avatar-${px}`} aria-hidden="true"
          style={{ width: px, height: px, background: `var(--lane-${avatarColorIndex(email)})` }}>
      {avatarInitials(name, email)}
      {src !== '' && failed !== src && <img src={src} alt="" loading="lazy" onError={() => setFailed(src)} />}
    </span>
  )
})
