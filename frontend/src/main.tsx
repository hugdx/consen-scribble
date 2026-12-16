import React from 'react'
import { createRoot } from 'react-dom/client'
import { FluentProvider, webDarkTheme } from '@fluentui/react-components'
import './style.css'
import App from './App'

// Never show WebKit's own context menu (Reload, Inspect Element, …), not even
// in `wails dev`/-debug builds. The app's own menus are React components, so
// they still open; the inspector stays reachable with Ctrl+Shift+F12 in dev.
window.addEventListener('contextmenu', e => e.preventDefault())

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    {/* No className on the provider: Fluent copies it onto portal mount nodes (menus, dialogs, toasts). */}
    <FluentProvider theme={webDarkTheme} style={{ height: '100%' }}>
      <div className="app-root"><App /></div>
    </FluentProvider>
  </React.StrictMode>
)
