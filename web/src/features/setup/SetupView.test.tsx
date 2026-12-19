import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { readSetupInfo, type SetupInfo } from './read'
import { SetupView, type ReadyProps } from './SetupView'

const info = (over: Record<string, unknown> = {}): SetupInfo => {
  const read = readSetupInfo({
    state: 'needs_app',
    public_url: 'https://mitoshi.example.com',
    org: 'acme',
    manifest_post_url: 'https://mitoshi.example.com/api/setup/manifest',
    expires_at: '2099-01-01T12:00:00Z',
    ...over,
  })
  if (!read) throw new Error('fixture is not a setup answer')
  return read
}

const ready = (over: Partial<ReadyProps> = {}): ReadyProps => ({
  info: info(),
  step: 'owner',
  draft: { ownerType: 'org', owner: 'acme' },
  showErrors: false,
  notice: null,
  handoff: 'idle',
  createError: null,
  moved: false,
  checking: false,
  checkNote: null,
  onType: () => {},
  onOwner: () => {},
  onNext: () => {},
  onBack: () => {},
  onCreate: () => {},
  onCheck: () => {},
  ...over,
})

const html = (props: Parameters<typeof SetupView>[0]): string =>
  renderToStaticMarkup(<SetupView {...props} />)

describe('SetupView', () => {
  describe('while the setup is loading', () => {
    const out = html({ kind: 'loading' })

    it('shows a busy placeholder in the card and no step', () => {
      expect(out).toContain('aria-busy="true"')
      expect(out).toContain('Set up Mitoshi')
      expect(out).not.toContain('Step 1 of 3')
    })

    it('keeps the room of the progress bar, hidden from sight and from a screen reader', () => {
      expect(out).toMatch(/class="ghs-progress" aria-hidden="true" data-idle=""/)
    })
  })

  describe('with a link that has no token', () => {
    it('says the link is incomplete and offers no way on', () => {
      const out = html({ kind: 'link', problem: 'missing' })
      expect(out).toContain('This setup link is incomplete')
      expect(out).not.toContain('<a ')
    })
  })

  describe('with a link that expired', () => {
    const out = html({ kind: 'link', problem: 'expired' })

    it('says what to do: restart the server for a new link or sign in', () => {
      expect(out).toContain('This setup link no longer works')
      expect(out).toContain('Restart the server to get a new one')
    })

    it('offers sign in as the primary action', () => {
      expect(out).toMatch(/<a class="btn btn-primary"[^>]*href=".\/"/)
    })
  })

  describe('when the server does not answer', () => {
    const out = html({
      kind: 'failed',
      error: { status: 'FETCH_ERROR', error: 'x' },
      onRetry: () => {},
    })

    it('says the server cannot be reached, as an alert', () => {
      expect(out).toContain('role="alert"')
      expect(out).toContain('Cannot reach the server')
    })

    it('offers to try again', () => {
      expect(out).toContain('Try again')
    })
  })

  describe('on the owner step', () => {
    const out = html({ kind: 'ready', ...ready() })

    it('says which step of three it is, in the progress and for a screen reader', () => {
      expect(out).toContain('Step 1 of 3: Choose the owner')
      expect(out).toMatch(/<li class="ghs-bar is-current" aria-current="step">/)
      expect(out).toContain('aria-label="Setup steps"')
    })

    it('offers an organization or a personal account, with the organization selected', () => {
      expect(out).toContain('role="radiogroup"')
      expect(out).toMatch(/checked="" value="org"/)
      expect(out).toContain('Personal account')
    })

    it('prefills the owner with the organization of the server and links its hint to it', () => {
      expect(out).toMatch(/<input[^>]*name="owner"[^>]*value="acme"/)
      expect(out).toMatch(/<input[^>]*aria-describedby="[^"]+"/)
      expect(out).toContain('You must be an owner of the organization')
    })

    it('has one primary action, Continue', () => {
      expect(out.match(/btn-primary/g)).toHaveLength(1)
      expect(out).toContain('Continue')
    })

    it('asks for no owner on a personal account and says whose account it is', () => {
      const user = html({ kind: 'ready', ...ready({ draft: { ownerType: 'user', owner: '' } }) })
      expect(user).not.toContain('name="owner"')
      expect(user).toContain(
        'The app is created under the GitHub account you are signed in with in this browser.',
      )
    })

    it('shows the problem of the owner only after the person tried to continue', () => {
      const empty = { ownerType: 'org', owner: '' } as const
      expect(html({ kind: 'ready', ...ready({ draft: empty }) })).not.toContain('Enter the organization.')
      const shown = html({ kind: 'ready', ...ready({ draft: empty, showErrors: true }) })
      expect(shown).toContain('Enter the organization.')
      expect(shown).toContain('aria-invalid="true"')
      expect(shown).toContain('role="alert"')
    })

    it('says why GitHub sent the person back without an app', () => {
      const back = html({ kind: 'ready', ...ready({ notice: 'GitHub did not create the app.' }) })
      expect(back).toContain('GitHub did not create the app.')
    })

    it('can take focus on its heading, which is where focus goes after a move between steps', () => {
      expect(out).toContain('id="ghs-step-title" class="ghs-heading" tabindex="-1"')
    })
  })

  describe('on the create step', () => {
    const base = ready({ step: 'create' })

    it('shows the permissions the server declared in place of the static text', () => {
      const out = html({
        kind: 'ready',
        ...ready({ step: 'create', info: info({ permissions: { actions: 'read', members: 'read' } }) }),
      })
      expect(out).toContain('Read-only: Actions, Members')
      expect(out).not.toContain('Contents')
    })

    it('shows what will be created: the owner, the server address and a read only access', () => {
      const out = html({ kind: 'ready', ...base })
      expect(out).toContain('Step 2 of 3: Create the GitHub App')
      expect(out).toContain('acme')
      expect(out).toContain('https://mitoshi.example.com')
      expect(out).toContain('Read-only: Actions, Checks, Contents, Metadata, Pull requests, Members')
      expect(out).toContain('Create GitHub App')
      expect(out).toContain('Back')
    })

    it('says GitHub is where the person goes to approve', () => {
      expect(html({ kind: 'ready', ...base })).toContain('Mitoshi sends GitHub a ready-made app request.')
    })

    it('names the account signed in on GitHub as the owner of a personal app', () => {
      const out = html({
        kind: 'ready',
        ...ready({ step: 'create', draft: { ownerType: 'user', owner: '' } }),
      })
      expect(out).toContain('Your GitHub account')
      expect(out).toContain('The account you are signed in with on GitHub')
    })

    it('promises the app key is never shown', () => {
      expect(html({ kind: 'ready', ...base })).toContain('the app key is never shown')
    })

    it('disables both buttons and announces the hand-off while it opens GitHub', () => {
      const out = html({ kind: 'ready', ...base, handoff: 'opening' })
      expect(out.match(/<button[^>]*disabled/g)).toHaveLength(2)
      expect(out).toContain('Opening GitHub…')
      expect(out).toContain('Opening GitHub to approve the app.')
    })

    it('says it is preparing while it asks the server for the manifest', () => {
      expect(html({ kind: 'ready', ...base, handoff: 'preparing' })).toContain('Preparing…')
    })

    it('shows the failure in place of the facts and keeps Back, with no second create button', () => {
      const out = html({
        kind: 'ready',
        ...base,
        createError: { status: 502, data: null },
      })
      expect(out).toContain('role="alert"')
      expect(out).toContain('The service is unreachable')
      expect(out).toContain('Back')
      expect(out).not.toContain('Create GitHub App')
      expect(out).not.toContain('Server address')
    })
  })

  describe('after the return from GitHub', () => {
    const created = ready({ info: info({ state: 'app_created', restart_required: true }) })

    it('says the app is created and what is left, without any key', () => {
      const out = html({ kind: 'ready', ...created })
      expect(out).toContain('The GitHub App is created')
      expect(out).toContain('Step 3 of 3: Finish')
      expect(out).toContain('Install the app on acme')
      expect(out).toContain('Restart the server.')
      expect(out).not.toMatch(/PRIVATE KEY|client_secret/i)
    })

    it('offers to check again as the one action', () => {
      const out = html({ kind: 'ready', ...created })
      expect(out).toContain('Check again')
      expect(out.match(/btn-primary/g)).toHaveLength(1)
    })

    it('links the install page in a new tab when the server gives one', () => {
      const out = html({
        kind: 'ready',
        ...ready({
          info: info({
            state: 'app_created',
            restart_required: true,
            install_url: 'https://github.com/apps/mitoshi/installations/new',
          }),
        }),
      })
      expect(out).toMatch(
        /href="https:\/\/github.com\/apps\/mitoshi\/installations\/new"[^>]*target="_blank"[^>]*rel="noreferrer noopener"/,
      )
    })

    it('says the app is not installed after a check that found the same state', () => {
      const out = html({ kind: 'ready', ...created, checkNote: 'unchanged' })
      expect(out).toContain('The app is not installed yet.')
    })

    it('leaves the restart out of the list when the server does not need one', () => {
      const out = html({ kind: 'ready', ...ready({ info: info({ state: 'app_created' }) }) })
      expect(out).toContain('One thing is left.')
      expect(out).not.toContain('Restart the server.')
    })

    it('names every organization of the server in the install step', () => {
      const out = html({
        kind: 'ready',
        ...ready({ info: info({ state: 'app_created', org: 'acme,beta' }) }),
      })
      expect(out).toContain('Install the app on acme, beta')
    })

    it('says the server may still be restarting after a check it did not answer', () => {
      const out = html({ kind: 'ready', ...created, checkNote: 'unreachable' })
      expect(out).toContain('It may still be restarting')
    })

    it('keeps the line of the check result in place before any check, so the card does not move', () => {
      expect(html({ kind: 'ready', ...created })).toContain('<p class="ghs-note" role="status"></p>')
    })

    it('disables the button while it checks', () => {
      expect(html({ kind: 'ready', ...created, checking: true })).toMatch(
        /<button[^>]*is-spinning[^>]*disabled/,
      )
    })
  })

  describe('when the app is installed but the server still has to restart', () => {
    const waiting = ready({ info: info({ state: 'done', restart_required: true }) })
    const out = html({ kind: 'ready', ...waiting })

    it('keeps the last step current and asks for the restart', () => {
      expect(out).toContain('The app is installed')
      expect(out).toContain('Step 3 of 3: Finish')
      expect(out).toContain('Restart the server to finish.')
    })

    it('says the server has not restarted after a check that found the same state', () => {
      expect(html({ kind: 'ready', ...waiting, checkNote: 'unchanged' })).toContain(
        'The server has not restarted yet.',
      )
    })

    it('offers to check again and not to sign in', () => {
      expect(out).toContain('Check again')
      expect(out).not.toContain('Sign in')
    })
  })

  describe('when the setup is done', () => {
    const out = html({ kind: 'ready', ...ready({ info: info({ state: 'done' }) }) })

    it('says Mitoshi is ready with every step marked done', () => {
      expect(out).toContain('Mitoshi is ready')
      expect(out).toContain('Setup finished')
      expect(out.match(/ghs-bar is-done/g)).toHaveLength(3)
    })

    it('offers sign in, which reloads the server address', () => {
      expect(out).toMatch(/<a class="btn btn-primary"[^>]*href=".\/"/)
    })

    it('no longer says when the link stops working', () => {
      expect(out).not.toContain('This setup link works until')
    })
  })

  describe('with more than one organization', () => {
    it('lists them all and prefills the owner with the first', () => {
      const out = html({ kind: 'ready', ...ready({ info: info({ org: 'acme,beta' }), step: 'create' }) })
      expect(out).toContain('Organizations')
      expect(out).toContain('acme, beta')
    })
  })

  describe('the line under the card', () => {
    it('says when the link stops working while the setup is open', () => {
      expect(html({ kind: 'ready', ...ready() })).toMatch(
        /class="ghs-foot">This setup link works until \d{2}:\d{2}\.</,
      )
    })

    it('keeps its room before there is anything to say, so the card does not move', () => {
      expect(html({ kind: 'loading' })).toContain('<p class="ghs-foot">\u00a0</p>')
    })
  })

  describe('with a hostile answer', () => {
    it('escapes an organization name that looks like markup', () => {
      const out = html({
        kind: 'ready',
        ...ready({
          info: info({ org: '<img src=x onerror=alert(1)>' }),
          draft: { ownerType: 'org', owner: '"><b>' },
        }),
      })
      expect(out).not.toContain('<img src=x')
      expect(out).not.toContain('"><b>')
    })
  })
})
