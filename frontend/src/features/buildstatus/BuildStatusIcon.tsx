import type { ReactElement } from 'react'
import {
  CheckmarkCircleFilled, ClockRegular, DismissCircleFilled, QuestionCircleRegular, SubtractCircleRegular, ArrowSyncCircleFilled,
} from '@fluentui/react-icons'
import type { BuildState } from '../../api/types'
import { STATE_LABEL } from './buildModel'
import { useTranslation } from 'react-i18next'

const ICONS: Record<BuildState, { icon: ReactElement; color: string }> = {
  success: { icon: <CheckmarkCircleFilled />, color: 'var(--colorPaletteGreenForeground1)' },
  failure: { icon: <DismissCircleFilled />, color: 'var(--colorPaletteRedForeground1)' },
  running: { icon: <ArrowSyncCircleFilled />, color: 'var(--colorBrandForeground1)' },
  pending: { icon: <ClockRegular />, color: 'var(--colorPaletteYellowForeground2)' },
  cancelled: { icon: <SubtractCircleRegular />, color: 'var(--muted)' },
  skipped: { icon: <SubtractCircleRegular />, color: 'var(--muted)' },
  unknown: { icon: <QuestionCircleRegular />, color: 'var(--muted)' },
}

/** The icon of a build state. The state name is its accessible label. */
export function BuildStatusIcon({ state }: { state: BuildState }) {
  const { t } = useTranslation()
  const i = ICONS[state] ?? ICONS.unknown
  return <span className="build-icon" role="img" aria-label={t(`build.state.${state in STATE_LABEL ? state : 'unknown'}`)} style={{ color: i.color }}>{i.icon}</span>
}
