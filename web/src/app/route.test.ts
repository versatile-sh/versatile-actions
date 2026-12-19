import { describe, expect, it } from 'vite-plus/test'
import { href, parseRoute, repoOf, repoTabs, scopeRepoOf, settingsTabs, type Route } from './route'

describe('the queue route', () => {
  it('opens the fleet with every repository, and keeps a chosen filter in the address', () => {
    expect(parseRoute('#/queue')).toEqual({ name: 'queue' })
    expect(parseRoute('#/queue?repo=o/r')).toEqual({ name: 'queue', only: 'o/r' })
    expect(href({ name: 'queue' })).toBe('#/queue')
    expect(parseRoute(href({ name: 'queue', only: 'o/r' }))).toEqual({ name: 'queue', only: 'o/r' })
  })
  it('never counts as a repository scope', () => {
    expect(repoOf({ name: 'queue', only: 'o/r' })).toBeNull()
  })
})

describe('parseRoute', () => {
  it('reads a run route', () => {
    expect(parseRoute('#/run/versatile-sh/vtc/123/2')).toEqual({
      name: 'run',
      repo: 'versatile-sh/vtc',
      id: 123,
      attempt: 2,
    })
  })
  it('defaults the attempt to the latest', () => {
    expect(parseRoute('#/run/o/r/9')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 0 })
  })
  it('reads the job of a run route from the hash query', () => {
    expect(parseRoute('#/run/o/r/9/1?job=44')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      job: 44,
    })
    expect(parseRoute('#/run/o/r/9?job=44')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 0,
      job: 44,
    })
  })
  it('drops a job that is not a positive number', () => {
    expect(parseRoute('#/run/o/r/9/1?job=x')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 1 })
    expect(parseRoute('#/run/o/r/9/1?job=0')).toEqual({ name: 'run', repo: 'o/r', id: 9, attempt: 1 })
  })
  it('opens the fleet overview by default', () => {
    expect(parseRoute('')).toEqual({ name: 'overview' })
    expect(parseRoute('#/')).toEqual({ name: 'overview' })
    expect(parseRoute('#/run/o/r/x')).toEqual({ name: 'overview' })
    expect(parseRoute('#/nowhere')).toEqual({ name: 'overview' })
  })
  it('reads pull request routes', () => {
    expect(parseRoute('#/pr/o/r/12')).toEqual({ name: 'pr', repo: 'o/r', number: 12 })
    expect(parseRoute('#/pr/o/r/x')).toEqual({ name: 'overview' })
  })
  it('reads the portal pages', () => {
    expect(parseRoute('#/repos')).toEqual({ name: 'repos' })
    expect(parseRoute('#/local')).toEqual({ name: 'local' })
    expect(parseRoute('#/settings')).toEqual({ name: 'settings' })
    expect(parseRoute('#/settings/integrations')).toEqual({ name: 'settings', tab: 'integrations' })
    expect(parseRoute('#/settings/audit')).toEqual({ name: 'settings', tab: 'audit' })
    expect(parseRoute('#/settings/access')).toEqual({ name: 'settings', tab: 'access' })
    expect(parseRoute('#/settings/policy')).toEqual({ name: 'settings', tab: 'policy' })
    expect(parseRoute('#/settings/compliance')).toEqual({ name: 'settings', tab: 'compliance' })
    expect(parseRoute('#/admin')).toEqual({ name: 'overview' })
  })
  it('sends the old integrations and administration routes to Settings and keeps the query', () => {
    expect(parseRoute('#/integrations')).toEqual({ name: 'settings', tab: 'integrations' })
    expect(parseRoute('#/integrations?open=github')).toEqual({
      name: 'settings',
      tab: 'integrations',
      query: 'open=github',
    })
    expect(parseRoute('#/admin/audit?actor=ana&decision=deny')).toEqual({
      name: 'settings',
      tab: 'audit',
      query: 'actor=ana&decision=deny',
    })
    expect(parseRoute('#/admin/access')).toEqual({ name: 'settings', tab: 'access' })
    expect(parseRoute('#/admin/policy')).toEqual({ name: 'settings', tab: 'policy' })
    expect(parseRoute('#/admin/compliance')).toEqual({ name: 'settings', tab: 'compliance' })
    expect(parseRoute('#/admin/nowhere')).toEqual({ name: 'overview' })
    expect(href(parseRoute('#/integrations?open=github'))).toBe('#/settings/integrations?open=github')
  })
})

describe('the setup route', () => {
  it('reads the token and the error code of the hash query', () => {
    expect(parseRoute('#/setup?token=abc&error=exchange_failed')).toEqual({
      name: 'setup',
      token: 'abc',
      error: 'exchange_failed',
    })
  })

  it('is the route without a token for a link that has none', () => {
    expect(parseRoute('#/setup')).toEqual({ name: 'setup' })
    expect(parseRoute('#/setup?token=')).toEqual({ name: 'setup' })
  })

  it('writes a token that needs escaping in a form it reads back whole', () => {
    const route = { name: 'setup', token: 'a+b/c=d&e' } as const
    expect(parseRoute(href(route))).toEqual(route)
  })

  it('does not throw on a hostile setup hash', () => {
    for (const hash of ['#/setup?token=%', '#/setup/%E0%A4%A?token=x', '#/setup?token=%00']) {
      expect(() => parseRoute(hash)).not.toThrow()
    }
  })
})

describe('repository scope', () => {
  it('opens the overview tab of a repository by default', () => {
    expect(parseRoute('#/r/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'overview' })
    expect(parseRoute('#/r/o/r/nowhere')).toEqual({ name: 'repo', repo: 'o/r', tab: 'overview' })
  })
  it.each(repoTabs)('reads the %s tab', (tab) => {
    expect(parseRoute(`#/r/o/r/${tab}`)).toEqual({ name: 'repo', repo: 'o/r', tab })
  })
  it('falls back to the repository list without a full repository name', () => {
    expect(parseRoute('#/r')).toEqual({ name: 'repos' })
    expect(parseRoute('#/r/o')).toEqual({ name: 'repos' })
  })
  it('redirects the old repository pages to their tab', () => {
    expect(parseRoute('#/runs/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'pipelines' })
    expect(parseRoute('#/prs/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'prs' })
    expect(parseRoute('#/insights/o/r')).toEqual({ name: 'repo', repo: 'o/r', tab: 'insights' })
  })
  it('opens the pull requests of every repository for #/prs with no repository', () => {
    expect(parseRoute('#/prs')).toEqual({ name: 'prs' })
    expect(parseRoute('#/prs')).toEqual({ name: 'prs' })
  })
  it('opens the flaky tests of every repository for #/flaky and of one for #/flaky/owner/name', () => {
    expect(parseRoute('#/flaky')).toEqual({ name: 'flaky' })
    expect(parseRoute('#/flaky/o/r')).toEqual({ name: 'flaky', repo: 'o/r' })
    expect(href({ name: 'flaky' })).toBe('#/flaky')
    expect(href({ name: 'flaky', repo: 'o/r' })).toBe('#/flaky/o/r')
  })
  it('opens the pipelines of every repository for #/pipelines and #/runs with no repository', () => {
    expect(parseRoute('#/pipelines')).toEqual({ name: 'runs' })
    expect(parseRoute('#/runs')).toEqual({ name: 'runs' })
    expect(parseRoute('#/r/o/r/pipelines')).toEqual({ name: 'repo', repo: 'o/r', tab: 'pipelines' })
  })
  it('opens the repository picker for a page that needs one repository, never a repository', () => {
    for (const tab of ['insights', 'failures', 'logs', 'trends'] as const) {
      expect(parseRoute(`#/${tab}`)).toEqual({ name: 'pick', tab })
      expect(href({ name: 'pick', tab })).toBe(`#/${tab}`)
    }
  })
  it('never lands a sidebar page on a repository when the hash has none', () => {
    for (const hash of ['#/insights', '#/failures', '#/logs', '#/trends', '#/pipelines', '#/prs', '#/runs'])
      expect(repoOf(parseRoute(hash))).toBeNull()
  })
})

describe('alerting', () => {
  it('reads each tab and defaults to the rules', () => {
    expect(parseRoute('#/alerting')).toEqual({ name: 'alerting', tab: 'rules' })
    expect(parseRoute('#/alerting/rules')).toEqual({ name: 'alerting', tab: 'rules' })
    expect(parseRoute('#/alerting/sinks')).toEqual({ name: 'alerting', tab: 'sinks' })
    expect(parseRoute('#/alerting/thresholds')).toEqual({ name: 'alerting', tab: 'thresholds' })
    expect(parseRoute('#/alerting/nowhere')).toEqual({ name: 'alerting', tab: 'rules' })
  })
})

describe('settings', () => {
  it('reads each tab and keeps the bare page for the first one', () => {
    expect(parseRoute('#/settings')).toEqual({ name: 'settings' })
    expect(parseRoute('#/settings/detectors')).toEqual({ name: 'settings', tab: 'detectors' })
    expect(parseRoute('#/settings/tokens')).toEqual({ name: 'settings', tab: 'tokens' })
    expect(parseRoute('#/settings/nowhere')).toEqual({ name: 'settings' })
  })
})

describe('run focus', () => {
  it('reads the tab, the job, the log position and the pane of a run route', () => {
    expect(parseRoute('#/run/o/r/9/1?tab=jobs&job=44&pane=logs')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'jobs',
      job: 44,
      pane: 'logs',
    })
    expect(parseRoute('#/run/o/r/9/1?job=44&step=2&line=88')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      job: 44,
      step: 2,
      line: 88,
    })
  })
  it('drops a tab or a pane it does not know', () => {
    expect(parseRoute('#/run/o/r/9/1?tab=nope&pane=nope')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
    })
  })
})

describe('view state in the hash', () => {
  it('reads the shard groups of a run', () => {
    expect(parseRoute('#/run/o/r/9/1?tab=pipeline&open=a&open=b&shut=c')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'pipeline',
      open: ['a', 'b'],
      shut: ['c'],
    })
  })
  it('opens the timeline for an old canvas address, ignoring the view and node it carried', () => {
    expect(parseRoute('#/run/o/r/9/1?tab=pipeline&view=canvas&node=grp%3Atest')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'pipeline',
    })
    expect(parseRoute('#/run/o/r/9/1?view=canvas')).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
    })
  })
  it('reads the pull request filter of the prs tab only', () => {
    expect(parseRoute('#/r/o/r/prs?state=closed')).toEqual({
      name: 'repo',
      repo: 'o/r',
      tab: 'prs',
      state: 'closed',
    })
    expect(parseRoute('#/r/o/r/prs?state=nope')).toEqual({ name: 'repo', repo: 'o/r', tab: 'prs' })
    expect(parseRoute('#/r/o/r/logs?state=closed')).toEqual({ name: 'repo', repo: 'o/r', tab: 'logs' })
  })
  it('writes the open list without a state', () => {
    expect(href({ name: 'repo', repo: 'o/r', tab: 'prs' })).toBe('#/r/o/r/prs')
    expect(href({ name: 'repo', repo: 'o/r', tab: 'prs', state: 'all' })).toBe('#/r/o/r/prs?state=all')
  })
})

describe('href', () => {
  it('round-trips the routes the app emits', () => {
    const routes: Route[] = [
      { name: 'run', repo: 'o/r', id: 5, attempt: 1 },
      { name: 'run', repo: 'o/r', id: 5, attempt: 1, job: 77 },
      { name: 'run', repo: 'o/r', id: 5, attempt: 1, tab: 'jobs', job: 77, pane: 'logs' },
      { name: 'run', repo: 'o/r', id: 5, attempt: 1, tab: 'failures', job: 77, step: 3, line: 120 },
      {
        name: 'run',
        repo: 'o/r',
        id: 5,
        attempt: 1,
        tab: 'pipeline',
        job: 7,
        step: 2,
        open: ['a', 'b c'],
        shut: ['d'],
      },
      { name: 'run', repo: 'o/r', id: 5, attempt: 1, tab: 'pipeline', open: ['grp:test'] },
      { name: 'repo', repo: 'o/r', tab: 'prs', state: 'closed' },
      { name: 'repo', repo: 'o/r', tab: 'prs', state: 'all' },
      { name: 'pr', repo: 'o/r', number: 3 },
      { name: 'overview' },
      { name: 'repos' },
      { name: 'local' },
      { name: 'cost' },
      { name: 'settings' },
      { name: 'settings', tab: 'detectors' },
      { name: 'settings', tab: 'integrations', query: 'open=github' },
      ...settingsTabs.map((tab): Route => ({ name: 'settings', tab })),
      { name: 'prs' },
      { name: 'runs' },
      ...(['insights', 'failures', 'logs', 'trends'] as const).map((tab): Route => ({ name: 'pick', tab })),
      { name: 'login' },
      { name: 'login', error: 'denied' },
      { name: 'setup' },
      { name: 'setup', token: 'a1b2-c3' },
      { name: 'setup', token: 'a1b2-c3', error: 'github_refused' },
      { name: 'alerting', tab: 'rules' },
      { name: 'alerting', tab: 'sinks' },
      { name: 'alerting', tab: 'thresholds' },
      ...repoTabs.map((tab): Route => ({ name: 'repo', repo: 'o/r', tab })),
    ]
    for (const route of routes) expect(parseRoute(href(route))).toEqual(route)
  })
  it('writes the canonical form of an old route', () => {
    expect(href({ name: 'runs', repo: 'o/r' })).toBe('#/r/o/r/pipelines')
    expect(href({ name: 'prs', repo: 'o/r' })).toBe('#/r/o/r/prs')
    expect(href({ name: 'prs' })).toBe('#/prs')
    expect(href({ name: 'runs' })).toBe('#/pipelines')
    expect(href({ name: 'rules' })).toBe('#/alerting/rules')
    expect(href({ name: 'sinks' })).toBe('#/alerting/sinks')
    expect(href({ name: 'alerting' })).toBe('#/alerting/rules')
  })
  it('writes the repository overview without a tab and a repository-less scope as the list', () => {
    expect(href({ name: 'repo', repo: 'o/r', tab: 'overview' })).toBe('#/r/o/r')
    expect(href({ name: 'repo', repo: '', tab: 'trends' })).toBe('#/repos')
  })
})

describe('repoOf and scopeRepoOf', () => {
  it('names the repository of a repository route', () => {
    expect(repoOf({ name: 'repo', repo: 'o/r', tab: 'logs' })).toBe('o/r')
    expect(repoOf({ name: 'pr', repo: 'o/r', number: 1 })).toBe('o/r')
    expect(repoOf({ name: 'overview' })).toBeNull()
  })
  it('opens a scope for a repository page only, not for a run or a pull request', () => {
    expect(scopeRepoOf({ name: 'repo', repo: 'o/r', tab: 'logs' })).toBe('o/r')
    expect(scopeRepoOf({ name: 'run', repo: 'o/r', id: 1, attempt: 1 })).toBeNull()
    expect(scopeRepoOf({ name: 'repos' })).toBeNull()
  })
})

describe('hostile hashes', () => {
  it.each(['#/r/org/repo%', '#/r/org/%E0%A4%A', '#/run/o/r/%zz', '#/%'])('does not throw on %s', (hash) => {
    expect(() => parseRoute(hash)).not.toThrow()
  })

  it.each(['#/constructor', '#/__proto__', '#/toString', '#/admin/constructor', '#/admin/__proto__'])(
    'sends %s to the overview',
    (hash) => {
      expect(parseRoute(hash)).toEqual({ name: 'overview' })
    },
  )

  it('keeps the raw part when decoding fails', () => {
    expect(parseRoute('#/r/org/repo%')).toMatchObject({ name: 'repo', repo: 'org/repo%' })
  })
})

describe('run and pull request numbers', () => {
  it.each(['#/run/o/r/0', '#/run/o/r/-4', '#/run/o/r/1e3', '#/run/o/r/1.5', '#/pr/o/r/0'])(
    'refuses %s',
    (hash) => {
      expect(parseRoute(hash).name).toBe('overview')
    },
  )

  it('treats a negative attempt as the latest', () => {
    expect(parseRoute('#/run/o/r/9/-2')).toMatchObject({ id: 9, attempt: 0 })
  })

  it('returns the same object for the same hash', () => {
    expect(parseRoute('#/run/o/r/9')).toBe(parseRoute('#/run/o/r/9'))
  })
})

describe('link shortcuts', () => {
  it('point at the tabs they stand for', () => {
    expect(href({ name: 'runs', repo: 'o/r' })).toBe('#/r/o/r/pipelines')
    expect(href({ name: 'sinks' })).toBe('#/alerting/sinks')
  })
})
