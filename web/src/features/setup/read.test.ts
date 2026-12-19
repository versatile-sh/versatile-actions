import { describe, expect, it } from 'vite-plus/test'
import {
  failureOf,
  isGithubName,
  readManifestHandoff,
  readSetupInfo,
  setupErrorText,
  setupGone,
  setupStates,
} from './read'

const body = {
  state: 'needs_app',
  public_url: 'https://mitoshi.example.com',
  org: ' acme ',
  manifest_post_url: 'https://mitoshi.example.com/api/setup/manifest',
  permissions: { actions: 'read', pull_requests: 'read', bogus: 'owner', 'Bad Name': 'read' },
  expires_at: '2099-01-01T12:00:00Z',
}

describe('readSetupInfo', () => {
  it('keeps the state, the address, the organization and the time the link stops working', () => {
    expect(readSetupInfo(body)).toEqual({
      state: 'needs_app',
      publicUrl: 'https://mitoshi.example.com',
      org: 'acme',
      orgs: ['acme'],
      permissions: { actions: 'read', pull_requests: 'read' },
      installUrl: '',
      restartRequired: false,
      expiresAt: '2099-01-01T12:00:00Z',
    })
  })

  it('reads every organization the server lists as one comma separated text', () => {
    expect(readSetupInfo({ ...body, org: 'acme, beta ,,gamma' })).toMatchObject({
      org: 'acme',
      orgs: ['acme', 'beta', 'gamma'],
    })
  })

  it('reads no organization when the server names none', () => {
    expect(readSetupInfo({ ...body, org: '' })).toMatchObject({ org: '', orgs: [] })
  })

  it('reads that a restart is required only when the server says true', () => {
    expect(readSetupInfo({ ...body, state: 'app_created', restart_required: true })?.restartRequired).toBe(
      true,
    )
    expect(readSetupInfo({ ...body, restart_required: 'yes' })?.restartRequired).toBe(false)
  })

  it('drops a time that is not a date, so no broken time reaches the page', () => {
    expect(readSetupInfo({ ...body, expires_at: 'soon' })?.expiresAt).toBe('')
  })

  it.each(setupStates)('accepts the %s state', (state) => {
    expect(readSetupInfo({ ...body, state })?.state).toBe(state)
  })

  it.each([
    ['an unknown state', { ...body, state: 'broken' }],
    ['no state', { public_url: body.public_url }],
    ['an array', [body]],
    ['null', null],
  ])('refuses %s, so an unexpected answer is an error and not a blank page', (_name, input) => {
    expect(readSetupInfo(input)).toBeNull()
  })

  it('drops an address that is not http or https', () => {
    const info = readSetupInfo({
      ...body,
      public_url: 'javascript:alert(1)',
      install_url: 'ftp://example.com',
    })
    expect(info).toMatchObject({ publicUrl: '', installUrl: '' })
  })

  it('reads the install address when the server sends one', () => {
    expect(
      readSetupInfo({ ...body, install_url: 'https://github.com/apps/mitoshi/installations/new' }),
    ).toMatchObject({ installUrl: 'https://github.com/apps/mitoshi/installations/new' })
  })

  it('keeps nothing but its own fields, so a secret the server sent by mistake cannot reach the screen', () => {
    const info = readSetupInfo({
      ...body,
      private_key: '-----BEGIN RSA PRIVATE KEY-----',
      client_secret: 's3cret',
      token: 'tok',
    })
    expect(JSON.stringify(info)).not.toMatch(/PRIVATE|s3cret|tok/)
  })
})

describe('readManifestHandoff', () => {
  const post = 'https://github.com/organizations/acme/settings/apps/new?state=abc'

  it('keeps a manifest sent as a JSON string', () => {
    expect(readManifestHandoff({ post_url: post, manifest: '{"name":"mitoshi"}' })).toEqual({
      postUrl: post,
      manifest: '{"name":"mitoshi"}',
    })
  })

  it('turns a manifest sent as an object into the JSON string the form carries', () => {
    expect(readManifestHandoff({ post_url: post, manifest: { name: 'mitoshi', public: false } })).toEqual({
      postUrl: post,
      manifest: '{"name":"mitoshi","public":false}',
    })
  })

  it('accepts plain http only for a loopback host', () => {
    expect(readManifestHandoff({ post_url: 'http://127.0.0.1:4000/apps/new', manifest: '{}' })).not.toBeNull()
    expect(readManifestHandoff({ post_url: 'http://localhost:4000/apps/new', manifest: '{}' })).not.toBeNull()
    expect(readManifestHandoff({ post_url: 'http://github.example.com/apps/new', manifest: '{}' })).toBeNull()
  })

  it.each([
    ['a script address', { post_url: 'javascript:alert(1)', manifest: '{}' }],
    ['no address', { manifest: '{}' }],
    ['no manifest', { post_url: post }],
    ['an empty manifest', { post_url: post, manifest: '  ' }],
    ['a manifest that is a number', { post_url: post, manifest: 3 }],
    ['an array', [post]],
  ])('refuses %s', (_name, input) => {
    expect(readManifestHandoff(input)).toBeNull()
  })
})

describe('failureOf', () => {
  it.each([401, 403, 404, 410])('calls HTTP %s an expired link', (status) => {
    expect(failureOf({ status, data: null })).toBe('expired')
  })

  it('calls a request with no answer an unreachable server', () => {
    expect(failureOf({ status: 'FETCH_ERROR', error: 'x' })).toBe('unreachable')
  })

  it.each([400, 500, 502, 'PARSING_ERROR'])('calls HTTP %s something else', (status) => {
    expect(failureOf({ status })).toBe('other')
  })

  it('calls anything that is not an error object something else', () => {
    expect(failureOf(undefined)).toBe('other')
    expect(failureOf('boom')).toBe('other')
  })
})

describe('setupGone', () => {
  it.each([404, 410])('is true for HTTP %s', (status) => {
    expect(setupGone({ status, data: null })).toBe(true)
  })

  it('is true for an answer that is not the setup, which is what a server out of setup mode sends', () => {
    expect(setupGone({ status: 'PARSING_ERROR', originalStatus: 200 })).toBe(true)
  })

  it('is false for a server that did not answer or that failed', () => {
    expect(setupGone({ status: 'FETCH_ERROR', error: 'x' })).toBe(false)
    expect(setupGone({ status: 500 })).toBe(false)
  })
})

describe('setupErrorText', () => {
  it('says nothing without a code', () => {
    expect(setupErrorText(undefined)).toBeNull()
    expect(setupErrorText('')).toBeNull()
  })

  it('names what went wrong for a known code and what to do next', () => {
    expect(setupErrorText('github_refused')).toMatch(/did not create the app/)
    expect(setupErrorText('invalid_state')).toMatch(/Start again/)
  })

  it('gives a generic line for an unknown code and never echoes it', () => {
    const text = setupErrorText('<script>alert(1)</script>')
    expect(text).toBe('Setup did not finish. Try again.')
  })

  it('does not read the prototype chain', () => {
    expect(setupErrorText('constructor')).toBe('Setup did not finish. Try again.')
  })
})

describe('isGithubName', () => {
  it.each(['acme', 'Acme-Corp', 'a', 'a1-b2', 'x'.repeat(39)])('accepts %s', (name) => {
    expect(isGithubName(name)).toBe(true)
  })

  it.each(['', '-acme', 'acme-', 'ac--me', 'ac me', 'acme/repo', 'x'.repeat(40), 'ação'])(
    'refuses %j',
    (name) => {
      expect(isGithubName(name)).toBe(false)
    },
  )
})
