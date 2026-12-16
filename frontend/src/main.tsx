import React from 'react'
import { createRoot } from 'react-dom/client'
import { FluentProvider, webDarkTheme } from '@fluentui/react-components'
import './style.css'
import App from './App'

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    {/* No className on the provider: Fluent copies it onto portal mount nodes (menus, dialogs, toasts). */}
    <FluentProvider theme={webDarkTheme} style={{ height: '100%' }}>
      <div className="app-root"><App /></div>
    </FluentProvider>
  </React.StrictMode>
)
