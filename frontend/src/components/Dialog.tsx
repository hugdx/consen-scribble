import type { ReactNode } from 'react'
import {
  Dialog as FDialog, DialogActions, DialogBody, DialogContent, DialogSurface, DialogTitle,
} from '@fluentui/react-components'

/** Modal dialog (Fluent UI). Render conditionally; onClose on Esc / backdrop click. */
export function Dialog({ title, children, onClose, actions, wide, xwide, ignoreBackdropClick }: {
  title: ReactNode; children: ReactNode; onClose: () => void; actions?: ReactNode; wide?: boolean
  /** Nearly full-window surface (master/detail dialogs). */
  xwide?: boolean
  /** Ignore backdrop clicks (Esc still calls onClose). */
  ignoreBackdropClick?: boolean
}) {
  return (
    <FDialog open onOpenChange={(_, d) => { if (!d.open && !(ignoreBackdropClick && d.type === 'backdropClick')) onClose() }}>
      <DialogSurface className={xwide ? 'dialog-xwide' : wide ? 'dialog-wide' : 'dialog'}>
        <DialogBody>
          <DialogTitle>{title}</DialogTitle>
          <DialogContent className="dialog-body">{children}</DialogContent>
          {actions && <DialogActions>{actions}</DialogActions>}
        </DialogBody>
      </DialogSurface>
    </FDialog>
  )
}
