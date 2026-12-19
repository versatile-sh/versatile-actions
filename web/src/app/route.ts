import { useMemo, useSyncExternalStore } from 'react'
import { own } from '../lib/own'
import { LAST_REPO_KEY, readStored, writeStored } from './persist'

export type LogFocus = { job?: number; step?: number; line?: number }

export const runTabs = ['summary', 'pipeline', 'jobs', 'insights', 'failures', 'shards'] as const
export type RunTab = (typeof runTabs)[number]

export const jobPanes = ['steps', 'logs'] as const
export type JobPane = (typeof jobPanes)[number]

/** Pipeline selection and shard groups in the hash query: `open` and `shut` are the groups forced open or closed. */
export type RunFocus = LogFocus & {
  tab?: RunTab
  pane?: JobPane
  open?: string[]
  shut?: string[]
}

export const prFilters = ['closed', 'all'] as const
/** The pull request list filter kept in the hash of the prs tab; the open list is the default and is not written. */
export type PrFilter = (typeof prFilters)[number]

export const settingsSections = ['integrations', 'access', 'audit', 'policy', 'compliance'] as const
/** The sections of Settings that are whole pages of their own, each mounted under a tab. */
export type SettingsSection = (typeof settingsSections)[number]

export const settingsTabs = [
  'general',
  'detectors',
  'display',
  'data',
  'tokens',
  'cost',
  'ai',
  ...settingsSections,
] as const
export type SettingsTab = (typeof settingsTabs)[number]

export const integrationKeys = ['mcp', 'clients', 'tools', 'github', 'sources', 'sinks'] as const
/** The integration whose detail sheet is open, kept in the hash query of the integrations page as `open`. */
export type IntegrationKey = (typeof integrationKeys)[number]

export const repoTabs = ['overview', 'pipelines', 'prs', 'insights', 'failures', 'logs', 'trends'] as const
export type RepoTab = (typeof repoTabs)[number]

export const alertingTabs = ['rules', 'sinks', 'thresholds'] as const
export type AlertingTab = (typeof alertingTabs)[number]

export const pickTabs = ['insights', 'failures', 'logs', 'trends'] as const
/** A page that works on one repository and asks for it first; it never opens one on its own. */
export type PickTab = (typeof pickTabs)[number]

export type Route =
  | { name: 'overview' }
  | { name: 'repos' }
  | { name: 'repo'; repo: string; tab: RepoTab; state?: PrFilter }
  | ({ name: 'run'; repo: string; id: number; attempt: number } & RunFocus)
  | { name: 'pr'; repo: string; number: number }
  | { name: 'local' }
  | { name: 'cost' }
  | { name: 'alerting'; tab?: AlertingTab }
  | { name: 'settings'; tab?: SettingsTab; query?: string }
  | { name: 'login'; error?: string }
  | { name: 'setup'; token?: string; error?: string }
  | { name: 'runs'; repo?: string }
  | { name: 'prs'; repo?: string }
  | { name: 'flaky'; repo?: string }
  | { name: 'queue'; only?: string }
  | { name: 'pick'; tab: PickTab }
  | { name: 'rules' }
  | { name: 'sinks' }

const splitHash = (hash: string): { path: string; query: URLSearchParams } => {
  const raw = hash.replace(/^#\/?/, '')
  const at = raw.indexOf('?')
  return {
    path: at === -1 ? raw : raw.slice(0, at),
    query: new URLSearchParams(at === -1 ? '' : raw.slice(at + 1)),
  }
}

const safeDecode = (part: string): string => {
  try {
    return decodeURIComponent(part)
  } catch {
    return part
  }
}

const positive = (v: string | null): number | null => {
  if (v === null) return null
  if (!/^\d+$/.test(v)) return null
  const n = Number(v)
  return Number.isSafeInteger(n) && n > 0 ? n : null
}

const pages: Record<string, Route> = {
  repos: { name: 'repos' },
  local: { name: 'local' },
  cost: { name: 'cost' },
}

const isRepoTab = (v: string | undefined): v is RepoTab => repoTabs.some((t) => t === v)

const isAlertingTab = (v: string | undefined): v is AlertingTab => alertingTabs.some((t) => t === v)

const isSettingsTab = (v: string | undefined): v is SettingsTab => settingsTabs.some((t) => t === v)

/** True for a Settings tab that is a whole page of its own. */
export const isSettingsSection = (v: string | undefined): v is SettingsSection =>
  settingsSections.some((t) => t === v)

const settingsRoute = (tab: SettingsTab | undefined, query: URLSearchParams): Route => {
  const rest = query.toString()
  return { name: 'settings', ...(tab ? { tab } : {}), ...(rest ? { query: rest } : {}) }
}

const oneOf = <T extends string>(list: readonly T[], v: string | null): T | null =>
  list.find((x) => x === v) ?? null

const scoped = (repo: string, tab: RepoTab, state: PrFilter | null = null): Route =>
  repo ? { name: 'repo', repo, tab, ...(state === null ? {} : { state }) } : { name: 'repos' }

const names = (values: string[]): string[] => values.filter(Boolean)

const tabAliases: Record<string, RepoTab> = {
  runs: 'pipelines',
  prs: 'prs',
  insights: 'insights',
  failures: 'failures',
  logs: 'logs',
  trends: 'trends',
}

const isPickTab = (v: string): v is PickTab => pickTabs.some((t) => t === v)

const parseHash = (hash: string): Route => {
  const { path, query } = splitHash(hash)
  const parts = path.split('/').filter(Boolean).map(safeDecode)
  const head = parts[0] ?? ''
  if (head === 'run' && parts.length >= 4) {
    const id = positive(parts[3] ?? null)
    const attempt = Number(parts[4] ?? 0)
    const job = positive(query.get('job'))
    const step = positive(query.get('step'))
    const line = positive(query.get('line'))
    const tab = oneOf(runTabs, query.get('tab'))
    const pane = oneOf(jobPanes, query.get('pane'))
    const open = names(query.getAll('open'))
    const shut = names(query.getAll('shut'))
    if (id !== null) {
      const base = {
        name: 'run' as const,
        repo: `${parts[1]}/${parts[2]}`,
        id,
        attempt: Number.isSafeInteger(attempt) && attempt >= 0 ? attempt : 0,
      }
      return {
        ...base,
        ...(tab === null ? {} : { tab }),
        ...(job === null ? {} : { job }),
        ...(step === null ? {} : { step }),
        ...(line === null ? {} : { line }),
        ...(pane === null ? {} : { pane }),
        ...(open.length ? { open } : {}),
        ...(shut.length ? { shut } : {}),
      }
    }
  }
  if (head === 'r') {
    if (parts.length < 3) return { name: 'repos' }
    const tab = parts[3]
    const repoTab = isRepoTab(tab) ? tab : 'overview'
    return scoped(
      `${parts[1]}/${parts[2]}`,
      repoTab,
      repoTab === 'prs' ? oneOf(prFilters, query.get('state')) : null,
    )
  }
  const alias = Object.hasOwn(tabAliases, head) ? tabAliases[head] : undefined
  if (head === 'prs' && parts.length < 3) return { name: 'prs' }
  if (head === 'flaky')
    return parts.length >= 3 ? { name: 'flaky', repo: `${parts[1]}/${parts[2]}` } : { name: 'flaky' }
  if (head === 'pipelines' || (head === 'runs' && parts.length < 3)) return { name: 'runs' }
  if (alias && parts.length >= 3) return scoped(`${parts[1]}/${parts[2]}`, alias)
  if (isPickTab(head)) return { name: 'pick', tab: head }
  if (head === 'pr' && parts.length >= 4) {
    const number = positive(parts[3] ?? null)
    if (number !== null) return { name: 'pr', repo: `${parts[1]}/${parts[2]}`, number }
  }
  if (head === 'queue') {
    const only = query.get('repo')
    return only ? { name: 'queue', only } : { name: 'queue' }
  }
  if (head === 'login') {
    const error = query.get('error')
    return error ? { name: 'login', error } : { name: 'login' }
  }
  if (head === 'setup') {
    const token = query.get('token')
    const error = query.get('error')
    return { name: 'setup', ...(token ? { token } : {}), ...(error ? { error } : {}) }
  }
  if (head === 'admin') {
    const page = parts[1]
    return isSettingsSection(page) && page !== 'integrations'
      ? settingsRoute(page, query)
      : { name: 'overview' }
  }
  if (head === 'integrations') return settingsRoute('integrations', query)
  if (head === 'alerting') return { name: 'alerting', tab: isAlertingTab(parts[1]) ? parts[1] : 'rules' }
  if (head === 'settings') return settingsRoute(isSettingsTab(parts[1]) ? parts[1] : undefined, query)
  return own(pages, head) ?? { name: 'overview' }
}

let last: { hash: string; route: Route } | null = null

/** Parses a location hash; repeated calls with the same input return the same object. */
export const parseRoute = (hash: string): Route => {
  if (last && last.hash === hash) return last.route
  const route = parseHash(hash)
  last = { hash, route }
  return route
}

const focusQuery = (f: RunFocus): string => {
  const q = new URLSearchParams()
  if (f.tab) q.set('tab', f.tab)
  if (f.job) q.set('job', String(f.job))
  if (f.step) q.set('step', String(f.step))
  if (f.line) q.set('line', String(f.line))
  if (f.pane) q.set('pane', f.pane)
  for (const g of f.open ?? []) q.append('open', g)
  for (const g of f.shut ?? []) q.append('shut', g)
  const out = q.toString()
  return out ? `?${out}` : ''
}

const unreachable = (value: never): never => {
  throw new Error(`unhandled link target ${JSON.stringify(value)}`)
}

const repoHref = (repo: string, tab: RepoTab, state?: PrFilter): string =>
  !repo
    ? '#/repos'
    : tab === 'overview'
      ? `#/r/${repo}`
      : `#/r/${repo}/${tab}${tab === 'prs' && state ? `?state=${state}` : ''}`

export const href = (r: Route): string => {
  switch (r.name) {
    case 'overview':
      return '#/'
    case 'repos':
      return '#/repos'
    case 'repo':
      return repoHref(r.repo, r.tab, r.state)
    case 'runs':
      return r.repo ? repoHref(r.repo, 'pipelines') : '#/pipelines'
    case 'prs':
      return r.repo ? repoHref(r.repo, 'prs') : '#/prs'
    case 'flaky':
      return r.repo ? `#/flaky/${r.repo}` : '#/flaky'
    case 'queue':
      return r.only ? `#/queue?repo=${encodeURIComponent(r.only)}` : '#/queue'
    case 'pick':
      return `#/${r.tab}`
    case 'run':
      return `#/run/${r.repo}/${r.id}/${r.attempt}${focusQuery(r)}`
    case 'pr':
      return `#/pr/${r.repo}/${r.number}`
    case 'local':
      return '#/local'
    case 'cost':
      return '#/cost'
    case 'alerting':
      return `#/alerting/${r.tab ?? 'rules'}`
    case 'rules':
      return '#/alerting/rules'
    case 'sinks':
      return '#/alerting/sinks'
    case 'settings':
      return `${r.tab ? `#/settings/${r.tab}` : '#/settings'}${r.query ? `?${r.query}` : ''}`
    case 'login':
      return r.error ? `#/login?error=${encodeURIComponent(r.error)}` : '#/login'
    case 'setup': {
      const q = new URLSearchParams()
      if (r.token) q.set('token', r.token)
      if (r.error) q.set('error', r.error)
      const rest = q.toString()
      return rest ? `#/setup?${rest}` : '#/setup'
    }
    default:
      return unreachable(r)
  }
}

export const repoOf = (r: Route): string | null => ('repo' in r ? (r.repo ?? null) : null)

/** The React key of the page a route opens: one per entity page (run, pull request), none otherwise.
 * A switch of repository then reuses the scope in place. */
export const pageKey = (r: Route): string | undefined => {
  switch (r.name) {
    case 'run':
      return `${r.repo}/${r.id}/${r.attempt}`
    case 'pr':
      return `${r.repo}/${r.number}`
    default:
      return undefined
  }
}

export const scopeRepoOf = (r: Route): string | null => (r.name === 'repo' && r.repo ? r.repo : null)

const legacyHeads = new Set([...Object.keys(tabAliases), 'admin', 'integrations'])

let lastRepo = readStored(LAST_REPO_KEY) ?? ''

const settle = (): void => {
  const hash = location.hash
  const head = splitHash(hash).path.split('/').find(Boolean) ?? ''
  const route = parseRoute(hash)
  const repo = repoOf(route)
  if (repo && repo !== lastRepo) {
    lastRepo = repo
    writeStored(LAST_REPO_KEY, repo)
  }
  const next = href(route)
  if (legacyHeads.has(head) && next !== hash)
    history.replaceState(history.state, '', `${location.pathname}${location.search}${next}`)
}

if (typeof window !== 'undefined') {
  settle()
  addEventListener('hashchange', settle)
}

const subscribe = (cb: () => void) => {
  addEventListener('hashchange', cb)
  return () => removeEventListener('hashchange', cb)
}

export const useHash = (): string => useSyncExternalStore(subscribe, () => location.hash)

/** The route of the location hash, parsed again only when the hash changes. */
export const useRoute = (): Route => {
  const hash = useHash()
  return useMemo(() => parseRoute(hash), [hash])
}

export const useScopeRepo = (): string | null => scopeRepoOf(parseRoute(useHash()))

export const runHref = (r: { repo: string; id: number; attempt: number }, focus: RunFocus = {}): string =>
  href({ name: 'run', repo: r.repo, id: r.id, attempt: r.attempt, ...focus })

/** Rewrites the hash without a history entry and wakes every hash reader. */
export const replaceHash = (next: string): void => {
  if (next === location.hash) return
  const oldURL = location.href
  history.replaceState(history.state, '', `${location.pathname}${location.search}${next}`)
  dispatchEvent(new HashChangeEvent('hashchange', { oldURL, newURL: location.href }))
}
