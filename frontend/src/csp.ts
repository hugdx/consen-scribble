// Content Security Policy of the production bundle (injected into index.html
// by the plugin in vite.config.ts). The webview can reach Go bindings that run
// git, scripts and terminals, so a script injected through repository data
// must never run: scripts only from the app itself, no plugins, no <base> or
// form tricks. 'self' is the app origin; wails: is listed too because macOS
// and Linux serve the app from the wails:// scheme. Styles need
// 'unsafe-inline' (Fluent UI / Griffel and xterm inject <style>). Wails' own
// native calls into the page (ExecJS) are not subject to CSP.
export const prodCsp = [
  "default-src 'self' wails:",
  "script-src 'self' wails:",
  "style-src 'self' wails: 'unsafe-inline'",
  "img-src 'self' wails: data: blob:",
  "font-src 'self' wails: data:",
  "connect-src 'self' wails:",
  "worker-src 'self' wails:",
  "object-src 'none'",
  "base-uri 'none'",
  "form-action 'none'",
].join('; ')

// The dev server (Vite HMR) injects inline scripts, so dev keeps an
// image-only policy.
export const devCsp = "img-src 'self' data: blob:"
