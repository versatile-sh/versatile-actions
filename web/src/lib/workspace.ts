import { ownerOf } from './repo'

export type Preferences = {
  org: string
  favourites: string[]
  updated_at?: string
}

export type Scope = 'all' | 'favourites'

export const LOCAL_ORG = 'local'

export const emptyPreferences = (): Preferences => ({ org: '', favourites: [] })

const lower = (s: string): string => s.toLowerCase()

export const sameOrg = (a: string, b: string): boolean => lower(a) === lower(b)

export const sameRepo = (a: string, b: string): boolean => lower(a) === lower(b)

const hasRepo = (list: string[], repo: string): boolean => list.some((r) => sameRepo(r, repo))

const without = (list: string[], repo: string): string[] => list.filter((r) => !sameRepo(r, repo))

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

const REPO_REF = /^[A-Za-z0-9_.-]{1,100}\/[A-Za-z0-9_.-]{1,100}$/

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string' && REPO_REF.test(x)) : []

/** The preferences a stored or received value stands for; anything that is not a document gives null, and a bad or retired part is dropped. */
export const readPreferences = (v: unknown): Preferences | null => {
  if (!isRecord(v)) return null
  const at = v['updated_at']
  return {
    org: typeof v['org'] === 'string' ? v['org'] : '',
    favourites: strings(v['favourites']),
    ...(typeof at === 'string' ? { updated_at: at } : {}),
  }
}

/** What the server accepts: the document without the fields it sets itself. */
export const bodyOf = ({ org, favourites }: Preferences): Omit<Preferences, 'updated_at'> => ({
  org,
  favourites,
})

export const isEmpty = (p: Preferences): boolean => p.org === '' && p.favourites.length === 0

export const toggleFavourite = (p: Preferences, repo: string): Preferences => ({
  ...p,
  favourites: hasRepo(p.favourites, repo) ? without(p.favourites, repo) : [...p.favourites, repo],
})

export const isFavourite = (p: Preferences, repo: string): boolean => hasRepo(p.favourites, repo)

export const favouritesFirst = (repos: string[], p: Preferences): string[] => [
  ...repos.filter((r) => isFavourite(p, r)),
  ...repos.filter((r) => !isFavourite(p, r)),
]

export const inOrg = (repos: string[], org: string): string[] => repos.filter((r) => sameOrg(ownerOf(r), org))

/** The favourites of one organization, in the order of the list given. */
export const favouritesOf = (repos: string[], p: Preferences, org: string): string[] =>
  inOrg(repos, org).filter((r) => isFavourite(p, r))

/** The repositories of an organization a scope lets through, favourites first. */
export const scopeRepos = (repos: string[], scope: Scope, p: Preferences, org: string): string[] =>
  scope === 'favourites' ? favouritesOf(repos, p, org) : favouritesFirst(inOrg(repos, org), p)

/** The organizations the server names in one comma separated text, trimmed and without blanks. */
export const listOrgs = (text: string): string[] =>
  text
    .split(',')
    .map((o) => o.trim())
    .filter(Boolean)

/** The organizations of a list of repositories, the first spelling of each, `local` last. */
export const orgsOf = (repos: string[]): string[] => {
  const seen = new Map<string, string>()
  for (const r of repos) {
    const owner = ownerOf(r)
    if (owner !== '' && !seen.has(lower(owner))) seen.set(lower(owner), owner)
  }
  return [...seen.values()].toSorted(
    (a, b) => Number(sameOrg(a, LOCAL_ORG)) - Number(sameOrg(b, LOCAL_ORG)) || a.localeCompare(b),
  )
}

/** The organization the screen is in: the open repository's, else the one the person chose, else the first, always spelled as the list spells it. */
export const resolveOrg = (orgs: string[], routeRepo: string, saved: string): string => {
  if (routeRepo !== '') {
    const owner = ownerOf(routeRepo)
    return orgs.find((o) => sameOrg(o, owner)) ?? owner
  }
  return orgs.find((o) => sameOrg(o, saved)) ?? orgs[0] ?? ''
}

export const orgLabel = (org: string): string => (sameOrg(org, LOCAL_ORG) ? 'Local' : org)

/** The first repository to remember in an organization, so a shortcut that needs one has one. */
export const firstRepoOf = (repos: string[], org: string): string => inOrg(repos, org).toSorted()[0] ?? ''
