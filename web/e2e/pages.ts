import type { Page } from '@playwright/test'

export const REPO = 'versatile-sh/vtc'
export const RUN = `${REPO}/50322554217/0`

export type PageCase = {
  id: string
  hash: string
  query?: string
  prepare?: (page: Page) => Promise<void>
}

const clickTab = (name: string) => async (page: Page) => {
  await page.getByRole('tab', { name, exact: true }).click()
}

const settingsTabs = ['General', 'Detectors', 'Display', 'Data', 'Tokens & connection']

const runTabs = ['summary', 'pipeline', 'jobs', 'insights', 'failures', 'shards']

const repoTabs = ['overview', 'pipelines', 'prs', 'insights', 'failures', 'logs', 'trends']

export const pages: PageCase[] = [
  { id: 'fleet-home', hash: '#/' },
  { id: 'repositories', hash: '#/repos' },
  ...repoTabs.map((t) => ({
    id: `repo-${t}`,
    hash: t === 'overview' ? `#/r/${REPO}` : `#/r/${REPO}/${t}`,
  })),
  ...runTabs.map((t) => ({
    id: `run-${t}`,
    hash: t === 'summary' ? `#/run/${RUN}` : `#/run/${RUN}?tab=${t}`,
  })),
  { id: 'run-small', hash: `#/run/${RUN}`, query: 'run=small' },
  ...['704', '709', '712'].map((n) => ({ id: `pr-${n}`, hash: `#/pr/${REPO}/${n}` })),
  { id: 'alerting-rules', hash: '#/alerting/rules' },
  { id: 'alerting-sinks', hash: '#/alerting/sinks' },
  { id: 'alerting-thresholds', hash: '#/alerting/thresholds' },
  { id: 'trends', hash: `#/trends/${REPO}` },
  { id: 'logs', hash: `#/logs/${REPO}` },
  { id: 'failures', hash: `#/failures/${REPO}` },
  { id: 'insights', hash: `#/insights/${REPO}` },
  { id: 'local-runs', hash: '#/local' },
  ...settingsTabs.map((t) => ({
    id: `settings-${t.split(' ')[0]?.toLowerCase()}`,
    hash: '#/settings',
    prepare: clickTab(t),
  })),
  { id: 'integrations', hash: '#/settings/integrations' },
  { id: 'access', hash: '#/settings/access' },
  { id: 'audit', hash: '#/settings/audit' },
  { id: 'policy', hash: '#/settings/policy' },
  { id: 'compliance', hash: '#/settings/compliance' },
  { id: 'login', hash: '#/login' },
  { id: 'login-error', hash: '#/login?error=denied' },
  { id: 'setup', hash: '#/setup?token=demo' },
]

export type StateCase = {
  id: string
  hash: string
  wideOnly?: boolean
  narrowOnly?: boolean
  skipNarrow?: boolean
  setup?: (page: Page) => Promise<void>
  collapsed?: boolean
}

const openDropdown = (name: string) => async (page: Page) => {
  const trigger = page.getByRole('button', { name: new RegExp(`^${name}`) }).first()
  await trigger.click()
}

export const states: StateCase[] = ['#/', `#/run/${RUN}`, `#/r/${REPO}/pipelines`].flatMap((hash, i) => {
  const tag = ['fleet', 'run', 'repo'][i] ?? 'page'
  return [
    { id: `${tag}-sidebar-collapsed`, hash, wideOnly: true, collapsed: true },
    {
      id: `${tag}-help-drawer`,
      hash,
      skipNarrow: true,
      setup: async (page: Page) => {
        await page.getByRole('button', { name: /^Help, setup guide/ }).click()
        await page.getByRole('dialog', { name: 'Help' }).waitFor()
      },
    },
    {
      id: `${tag}-command-palette`,
      hash,
      setup: async (page: Page) => {
        await page.keyboard.press('Control+k')
        await page.getByRole('combobox').first().waitFor()
      },
    },
    { id: `${tag}-time-range-dropdown`, hash, setup: openDropdown('Time range') },
    {
      id: `${tag}-nav-drawer`,
      hash,
      narrowOnly: true,
      setup: async (page: Page) => {
        await page.getByRole('button', { name: 'Open menu' }).click()
      },
    },
  ]
})
