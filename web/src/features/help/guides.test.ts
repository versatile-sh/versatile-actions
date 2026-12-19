import { describe, expect, it } from 'vite-plus/test'
import { bundledSlugs, GUIDES, guideForRoute, guideTitle } from './guides'

describe('guides', () => {
  it('lists every guide once', () => {
    const slugs = GUIDES.map((g) => g.slug)
    expect(new Set(slugs).size).toBe(slugs.length)
  })

  it('maps every page to a listed guide', () => {
    const slugs = new Set(GUIDES.map((g) => g.slug))
    for (const name of [
      'overview',
      'repos',
      'repo-pipelines',
      'run',
      'repo-insights',
      'local',
      'settings',
      'audit',
    ] as const)
      expect(slugs.has(guideForRoute(name))).toBe(true)
  })

  it('bundles exactly the pages the drawer lists, so a renamed doc fails here and not in production', () => {
    expect(bundledSlugs().toSorted()).toEqual(GUIDES.map((g) => g.slug).toSorted())
    expect(bundledSlugs()).toHaveLength(26)
  })

  it('falls back to the slug for an unknown guide', () => {
    expect(guideTitle('03-the-portal')).toBe('The portal')
    expect(guideTitle('99-x')).toBe('99-x')
  })
})
