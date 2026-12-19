import { describe, expect, it } from 'vite-plus/test'
import {
  bodyOf,
  emptyPreferences,
  favouritesFirst,
  favouritesOf,
  firstRepoOf,
  inOrg,
  isEmpty,
  listOrgs,
  orgsOf,
  readPreferences,
  resolveOrg,
  scopeRepos,
  toggleFavourite,
  type Preferences,
} from './workspace'

const repos = ['acme/web', 'acme/api', 'acme/docs', 'zed/lib', 'local/scratch']

const prefs = (over: Partial<Preferences> = {}): Preferences => ({
  ...emptyPreferences(),
  org: 'acme',
  ...over,
})

describe('listOrgs', () => {
  it('splits the comma separated text of the server and trims it', () => {
    expect(listOrgs('acme, beta ,,gamma')).toEqual(['acme', 'beta', 'gamma'])
  })

  it('is empty for an empty text', () => {
    expect(listOrgs('')).toEqual([])
  })
})

describe('organizations', () => {
  it('lists each owner once, with local last', () => {
    expect(orgsOf(repos)).toEqual(['acme', 'zed', 'local'])
    expect(orgsOf(['A/x', 'a/y'])).toEqual(['A'])
  })

  it('opens the organization of the open repository before the saved one', () => {
    const orgs = orgsOf(repos)
    expect(resolveOrg(orgs, 'zed/lib', 'acme')).toBe('zed')
    expect(resolveOrg(orgs, 'ZED/lib', 'acme')).toBe('zed')
    expect(resolveOrg(orgs, 'gone/lib', 'acme')).toBe('gone')
    expect(resolveOrg(orgs, '', 'ZED')).toBe('zed')
    expect(resolveOrg(orgs, '', 'gone')).toBe('acme')
    expect(resolveOrg([], '', 'acme')).toBe('')
  })

  it('keeps only the repositories of one organization, whatever the case', () => {
    expect(inOrg(repos, 'ACME')).toEqual(['acme/web', 'acme/api', 'acme/docs'])
    expect(firstRepoOf(repos, 'acme')).toBe('acme/api')
    expect(firstRepoOf(repos, 'nobody')).toBe('')
  })
})

describe('favourites', () => {
  it('toggle on and off, ignoring the case of the name', () => {
    const on = toggleFavourite(emptyPreferences(), 'acme/web')
    expect(on.favourites).toEqual(['acme/web'])
    expect(toggleFavourite(on, 'ACME/Web').favourites).toEqual([])
  })

  it('go first without reordering the rest', () => {
    const p = prefs({ favourites: ['acme/docs'] })
    expect(favouritesFirst(['acme/web', 'acme/api', 'acme/docs'], p)).toEqual([
      'acme/docs',
      'acme/web',
      'acme/api',
    ])
  })

  it('are listed for one organization only', () => {
    expect(favouritesOf(repos, prefs({ favourites: ['zed/lib', 'acme/docs'] }), 'acme')).toEqual([
      'acme/docs',
    ])
  })
})

describe('scopes', () => {
  const p = prefs({ favourites: ['acme/docs', 'zed/lib'] })

  it('let the whole organization through, favourites first', () => {
    expect(scopeRepos(repos, 'all', p, 'acme')).toEqual(['acme/docs', 'acme/web', 'acme/api'])
  })

  it('narrow to the favourites of the organization only', () => {
    expect(scopeRepos(repos, 'favourites', p, 'acme')).toEqual(['acme/docs'])
  })
})

describe('reading a stored document', () => {
  it('refuses what is not a document', () => {
    expect(readPreferences(null)).toBeNull()
    expect(readPreferences('x')).toBeNull()
  })

  it('keeps what is sound and drops the rest', () => {
    const read = readPreferences({
      org: 'acme',
      favourites: ['acme/web', 3],
      updated_at: '2026-12-18T10:00:00Z',
    })
    expect(read).toEqual({ org: 'acme', favourites: ['acme/web'], updated_at: '2026-12-18T10:00:00Z' })
  })

  it('reads a document an older version stored with categories as one without them', () => {
    const read = readPreferences({
      org: 'acme',
      favourites: ['acme/web'],
      categories: [{ id: 'c1', org: 'acme', name: 'Web', icon: 'globe', repos: ['acme/web'] }],
    })
    expect(read).toEqual({ org: 'acme', favourites: ['acme/web'] })
    expect(read).not.toHaveProperty('categories')
  })

  it('drops a favourite that is not an owner and a name', () => {
    expect(readPreferences({ favourites: ['acme/web', 'web', 'a/b/c', ' x/y'] })?.favourites).toEqual([
      'acme/web',
    ])
  })

  it('sends the server only what it accepts', () => {
    expect(bodyOf({ org: 'acme', favourites: ['acme/web'], updated_at: '2026-12-18T10:00:00Z' })).toEqual({
      org: 'acme',
      favourites: ['acme/web'],
    })
    expect(isEmpty(emptyPreferences())).toBe(true)
    expect(isEmpty(prefs())).toBe(false)
  })
})
