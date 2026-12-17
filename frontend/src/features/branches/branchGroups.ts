import type { Branch } from '../../api/types'

/**
 * Remote-tracking branches grouped by remote: the longest remote name that prefixes `name + '/'` wins
 * (remote names may contain '/', '.', spaces, unicode); unknown remotes fall back to the part before
 * the first '/'. Groups are sorted by remote; `short` is the name without `${remote}/`. Local branches are ignored.
 */
export function groupRemoteBranches(branches: Branch[], remotes: string[]): { remote: string; branches: { branch: Branch; short: string }[] }[] {
  const byLength = [...remotes].sort((a, b) => b.length - a.length)
  const groups = new Map<string, { branch: Branch; short: string }[]>()
  for (const branch of branches) {
    if (!branch.isRemote) continue
    // Longest configured name wins: with remotes 'a' and 'a/b', 'a/b/x' belongs to 'a/b'.
    const known = byLength.find(r => branch.name.startsWith(r + '/'))
    const slash = branch.name.indexOf('/')
    const remote = known ?? (slash < 0 ? branch.name : branch.name.slice(0, slash))
    const short = known || slash >= 0 ? branch.name.slice(remote.length + 1) : branch.name
    const list = groups.get(remote)
    if (list) list.push({ branch, short }); else groups.set(remote, [{ branch, short }])
  }
  return [...groups.entries()]
    .sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
    .map(([remote, list]) => ({ remote, branches: list }))
}
