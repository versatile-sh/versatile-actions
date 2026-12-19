import { describe, expect, it } from 'vite-plus/test'
import {
  APP_ACCESS,
  appAccess,
  currentStep,
  expiryNote,
  initialDraft,
  isFinished,
  checkNoteOf,
  ownerProblem,
  ownerToSend,
  retype,
  stepCaption,
  stepMarks,
} from './flow'

describe('initialDraft', () => {
  it('starts on the organization the server is set up for', () => {
    expect(initialDraft('acme')).toEqual({ ownerType: 'org', owner: 'acme' })
  })

  it('starts on a personal account when the server names no organization', () => {
    expect(initialDraft('')).toEqual({ ownerType: 'user', owner: '' })
  })
})

describe('retype', () => {
  it('brings the organization back when the type goes back to an organization', () => {
    expect(retype({ ownerType: 'user', owner: 'me' }, 'org', 'acme')).toEqual({
      ownerType: 'org',
      owner: 'acme',
    })
  })

  it('clears the owner for a personal account, which is not the organization', () => {
    expect(retype({ ownerType: 'org', owner: 'acme' }, 'user', 'acme')).toEqual({
      ownerType: 'user',
      owner: '',
    })
  })

  it('keeps what was typed when the type did not change', () => {
    const draft = { ownerType: 'org', owner: 'typed' } as const
    expect(retype(draft, 'org', 'acme')).toBe(draft)
  })
})

describe('ownerProblem', () => {
  it('asks for an organization when it is empty', () => {
    expect(ownerProblem({ ownerType: 'org', owner: ' ' })).toBe('Enter the organization.')
  })

  it('refuses a name GitHub cannot have', () => {
    expect(ownerProblem({ ownerType: 'org', owner: 'acme/repo' })).toMatch(/single hyphens/)
  })

  it('accepts a name with spaces around it, which is trimmed before it is sent', () => {
    expect(ownerProblem({ ownerType: 'org', owner: ' acme ' })).toBeUndefined()
  })

  it('asks for nothing on a personal account, which GitHub takes from the account signed in there', () => {
    expect(ownerProblem({ ownerType: 'user', owner: '' })).toBeUndefined()
    expect(ownerProblem({ ownerType: 'user', owner: 'not a name!' })).toBeUndefined()
  })
})

describe('ownerToSend', () => {
  it('sends the trimmed organization', () => {
    expect(ownerToSend({ ownerType: 'org', owner: ' acme ' })).toBe('acme')
  })

  it('sends no owner for a personal account, whatever was typed before', () => {
    expect(ownerToSend({ ownerType: 'user', owner: 'acme' })).toBe('')
  })
})

describe('checkNoteOf', () => {
  it('says nothing when the state moved on, because the card changes by itself', () => {
    expect(checkNoteOf('app_created', { kind: 'answered', state: 'done' })).toBeNull()
  })

  it('says the same state when nothing changed', () => {
    expect(checkNoteOf('app_created', { kind: 'answered', state: 'app_created' })).toBe('unchanged')
  })

  it('says the server restarted when the setup is gone and the normal server answers', () => {
    expect(checkNoteOf('done', { kind: 'gone', serverRunning: true })).toBe('restarted')
  })

  it('says the link expired when the setup is gone and no normal server answers, so Sign in is not offered', () => {
    expect(checkNoteOf('done', { kind: 'gone', serverRunning: false })).toBe('expired')
  })

  it('says the server did not answer when the check failed', () => {
    expect(checkNoteOf('done', { kind: 'failed' })).toBe('unreachable')
  })
})

describe('currentStep', () => {
  it('follows the chosen step while there is no app', () => {
    expect(currentStep('needs_app', 'owner')).toBe('owner')
    expect(currentStep('needs_app', 'create')).toBe('create')
  })

  it('is the last step once the server has the app, whatever was chosen', () => {
    expect(currentStep('app_created', 'owner')).toBe('finish')
    expect(currentStep('done', 'create')).toBe('finish')
  })
})

const statuses = (
  state: Parameters<typeof currentStep>[0],
  chosen: Parameters<typeof currentStep>[1],
  restartRequired = false,
) => stepMarks({ state, restartRequired }, chosen).map((m) => m.status)

describe('stepMarks', () => {
  it('marks the owner step as current first', () => {
    expect(statuses('needs_app', 'owner')).toEqual(['current', 'todo', 'todo'])
  })

  it('marks the owner as done on the create step', () => {
    expect(statuses('needs_app', 'create')).toEqual(['done', 'current', 'todo'])
  })

  it('marks both as done after the return from GitHub', () => {
    expect(statuses('app_created', 'owner', true)).toEqual(['done', 'done', 'current'])
  })

  it('keeps the last step current while an installed app waits for the restart', () => {
    expect(statuses('done', 'owner', true)).toEqual(['done', 'done', 'current'])
  })

  it('marks all done when nothing is left', () => {
    expect(statuses('done', 'owner')).toEqual(['done', 'done', 'done'])
  })
})

describe('isFinished', () => {
  it('is true only for an installed app on a server that no longer has to restart', () => {
    expect(isFinished({ state: 'done', restartRequired: false })).toBe(true)
    expect(isFinished({ state: 'done', restartRequired: true })).toBe(false)
    expect(isFinished({ state: 'app_created', restartRequired: false })).toBe(false)
  })
})

describe('expiryNote', () => {
  it('says nothing when the server gave no time', () => {
    expect(expiryNote('')).toBe('')
  })

  it('says the link works until a clock time', () => {
    expect(expiryNote('2099-01-01T12:00:00Z')).toMatch(/^This setup link works until \d{2}:\d{2}\.$/)
  })
})

describe('stepCaption', () => {
  it('says which step of three the person is on, by name', () => {
    expect(stepCaption(stepMarks({ state: 'needs_app', restartRequired: false }, 'create'))).toBe(
      'Step 2 of 3: Create the GitHub App',
    )
  })

  it('says the setup finished when no step is current', () => {
    expect(stepCaption(stepMarks({ state: 'done', restartRequired: false }, 'owner'))).toBe('Setup finished')
  })
})

describe('appAccess', () => {
  it('lists the permissions the server declared, read-only when all are read', () => {
    expect(appAccess({ pull_requests: 'read', actions: 'read', members: 'read' })).toBe(
      'Read-only: Actions, Members, Pull requests',
    )
  })

  it('groups by level when one is not read', () => {
    expect(appAccess({ actions: 'read', checks: 'write' })).toBe('Read: Actions; Write: Checks')
  })

  it('falls back to the static text, which names every manifest permission, when the server sent none', () => {
    expect(appAccess({})).toBe(APP_ACCESS)
    expect(APP_ACCESS).toMatch(/^Read-only.*Contents.*Members/)
  })
})
