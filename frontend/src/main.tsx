import React from 'react'
import { createRoot } from 'react-dom/client'
import { FluentProvider, webDarkTheme, webLightTheme, type Theme } from '@fluentui/react-components'
import './style.css'
import App from './App'
import { initSettings, useResolvedTheme } from './state/settings'
import type { ResolvedTheme } from './state/themePalette'

// Never show WebKit's own context menu (Reload, Inspect Element, …), not even
// in `wails dev`/-debug builds. The app's own menus are React components, so
// they still open; the inspector stays reachable with Ctrl+Shift+F12 in dev.
window.addEventListener('contextmenu', e => e.preventDefault())

// One compact type scale for the whole app (desktop git GUI density). Fluent
// controls use Base300 for their text, the app's own layout uses the same, so
// buttons, inputs, labels, lists and dialogs all render at 12px; captions and
// small badges use Base200, dialog titles Base500.
function appTheme(t: ResolvedTheme): Theme {
  return {
    ...(t === 'dark' ? webDarkTheme : webLightTheme),
    fontSizeBase100: '10px', lineHeightBase100: '14px',
    fontSizeBase200: '11px', lineHeightBase200: '14px',
    fontSizeBase300: '12px', lineHeightBase300: '16px',
    fontSizeBase400: '14px', lineHeightBase400: '20px',
    fontSizeBase500: '16px', lineHeightBase500: '22px',
    fontSizeBase600: '18px', lineHeightBase600: '24px',
  }
}

const THEMES: Record<ResolvedTheme, Theme> = { dark: appTheme('dark'), light: appTheme('light') }

function Root() {
  const resolved = useResolvedTheme()
  return (
    // No className on the provider: Fluent copies it onto portal mount nodes (menus, dialogs, toasts).
    <FluentProvider theme={THEMES[resolved]} style={{ height: '100%' }}>
      <div className="app-root"><App /></div>
    </FluentProvider>
  )
}

// The settings file is read before the first render so no component sees defaults first.
void initSettings().finally(() => createRoot(document.getElementById('root')!).render(
  <React.StrictMode><Root /></React.StrictMode>
))
