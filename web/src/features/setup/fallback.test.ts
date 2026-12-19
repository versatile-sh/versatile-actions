import { describe, expect, it } from 'vite-plus/test'
import demo from '../../../public/demo/setup.json'
import { setupFallback } from './fallback'
import { readSetupInfo } from './read'

describe('setupFallback', () => {
  it('boots a server with nothing configured on a setup link, so the setup page can say what is wrong itself', () => {
    expect(setupFallback('#/setup?token=abc')).toEqual({ mode: 'server', repos: [] })
  })

  it.each(['', '#/', '#/login', '#/repos', '#/settings'])(
    'does not stand in for the config on %j',
    (hash) => {
      expect(setupFallback(hash)).toBeNull()
    },
  )
})

describe('the demo setup answer', () => {
  it('is a setup answer the page reads, so the layout audit renders the first step', () => {
    expect(readSetupInfo(demo)).toMatchObject({ state: 'needs_app', org: 'acme' })
  })
})
