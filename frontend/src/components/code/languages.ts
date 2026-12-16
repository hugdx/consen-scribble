/** highlight.js language of a file, by name or extension; '' when unknown (plain text). */
export function langFor(path: string): string {
  const base = path.slice(path.lastIndexOf('/') + 1).toLowerCase()
  if (base in NAMES) return NAMES[base]
  if (base.startsWith('dockerfile') || base.endsWith('.dockerfile')) return 'dockerfile'
  const dot = base.lastIndexOf('.')
  return dot >= 0 ? EXT[base.slice(dot + 1)] ?? '' : ''
}

const NAMES: Record<string, string> = {
  makefile: 'makefile', gnumakefile: 'makefile', gemfile: 'ruby', rakefile: 'ruby', vagrantfile: 'ruby', podfile: 'ruby',
  '.gitconfig': 'ini', '.gitmodules': 'ini', '.editorconfig': 'ini', '.npmrc': 'ini',
  '.bashrc': 'bash', '.zshrc': 'bash', '.profile': 'bash', '.bash_profile': 'bash',
  'cmakelists.txt': 'cmake',
}

const EXT: Record<string, string> = {
  js: 'javascript', jsx: 'javascript', mjs: 'javascript', cjs: 'javascript',
  ts: 'typescript', tsx: 'typescript', mts: 'typescript', cts: 'typescript',
  json: 'json', jsonc: 'json', json5: 'json', webmanifest: 'json',
  go: 'go', c: 'c', h: 'c', cc: 'cpp', cpp: 'cpp', cxx: 'cpp', hpp: 'cpp', hh: 'cpp', hxx: 'cpp', ino: 'cpp', cu: 'cpp',
  m: 'objectivec', mm: 'objectivec', cs: 'csharp', csx: 'csharp', vb: 'vbnet',
  java: 'java', kt: 'kotlin', kts: 'kotlin', gradle: 'kotlin', scala: 'java', groovy: 'java',
  rs: 'rust', swift: 'swift', py: 'python', pyw: 'python', pyi: 'python', rb: 'ruby', rake: 'ruby', gemspec: 'ruby',
  pl: 'perl', pm: 'perl', php: 'php', lua: 'lua', r: 'r',
  sh: 'bash', bash: 'bash', zsh: 'bash', ksh: 'bash', fish: 'bash', ps1: 'powershell', psm1: 'powershell', psd1: 'powershell',
  sql: 'sql', graphql: 'graphql', gql: 'graphql',
  yaml: 'yaml', yml: 'yaml', toml: 'ini', ini: 'ini', cfg: 'ini', conf: 'ini', properties: 'ini',
  css: 'css', scss: 'scss', sass: 'scss', less: 'less',
  html: 'xml', htm: 'xml', xhtml: 'xml', xml: 'xml', svg: 'xml', xaml: 'xml', vue: 'xml', svelte: 'xml',
  csproj: 'xml', vbproj: 'xml', fsproj: 'xml', props: 'xml', targets: 'xml', plist: 'xml', resx: 'xml', xsd: 'xml', xsl: 'xml', config: 'xml',
  md: 'markdown', markdown: 'markdown', diff: 'diff', patch: 'diff', mk: 'makefile', cmake: 'cmake', wat: 'wasm',
}
