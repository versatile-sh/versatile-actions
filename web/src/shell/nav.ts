import type { RepoTab, Route } from '../app/route'
import type { IconName } from '../ui'

export type NavId =
  | 'overview'
  | 'runs'
  | 'prs'
  | 'repos'
  | 'local'
  | 'insights'
  | 'failures'
  | 'flaky'
  | 'logs'
  | 'trends'
  | 'queue'
  | 'cost'
  | 'alerting'
  | 'settings'

export type NavItem = {
  id: NavId
  label: string
  description: string
  icon: IconName
}

export type NavSection = { id: string; title: string | null; icon: IconName; items: NavItem[] }

export const navSections: NavSection[] = [
  {
    id: 'home',
    title: null,
    icon: 'home',
    items: [
      {
        id: 'overview',
        label: 'Home',
        description: 'Runs, failures, duration and cost of every followed repository at a glance.',
        icon: 'home',
      },
    ],
  },
  {
    id: 'observe',
    title: 'Observe',
    icon: 'grid',
    items: [
      {
        id: 'repos',
        label: 'Repositories',
        description: 'Followed repositories with health, success rate and median duration.',
        icon: 'repo',
      },
      {
        id: 'prs',
        label: 'Pull requests',
        description: 'Every open pull request of the followed repositories with the state of their checks.',
        icon: 'pr',
      },
      {
        id: 'runs',
        label: 'Pipelines',
        description: 'Workflow runs of every followed repository, newest first, with jobs and steps.',
        icon: 'workflow',
      },
      {
        id: 'local',
        label: 'Local runs',
        description: 'Commands you ran on this machine, measured like any other pipeline.',
        icon: 'terminal',
      },
    ],
  },
  {
    id: 'analyze',
    title: 'Analyze',
    icon: 'chart',
    items: [
      {
        id: 'insights',
        label: 'Insights',
        description: 'Findings of every detector, grouped, with the time they could save.',
        icon: 'chart',
      },
      {
        id: 'failures',
        label: 'Failures',
        description: 'Failed runs and what went wrong, ready to diagnose.',
        icon: 'alert',
      },
      {
        id: 'flaky',
        label: 'Flaky tests',
        description:
          'Tests that failed and passed on the same commit, ranked, with their history and quarantine.',
        icon: 'alert',
      },
      {
        id: 'logs',
        label: 'Logs explorer',
        description: 'Search log lines across runs with filters, facets and a histogram.',
        icon: 'logs',
      },
      {
        id: 'trends',
        label: 'Trends',
        description: 'How duration and failure rate move over time, per repository and workflow.',
        icon: 'trend',
      },
      {
        id: 'queue',
        label: 'Queue time',
        description:
          'How long jobs wait for a runner and how full each runner pool is, across every repository.',
        icon: 'clock',
      },
      {
        id: 'cost',
        label: 'CI cost',
        description:
          'Billable minutes and cost per repository, workflow and runner class, with the costliest jobs.',
        icon: 'chart',
      },
      {
        id: 'alerting',
        label: 'Alerting',
        description: 'Detector rules, notification sinks and the thresholds that raise findings.',
        icon: 'bell',
      },
    ],
  },
]

export const settingsItem: NavItem = {
  id: 'settings',
  label: 'Settings',
  description: 'Followed repositories, polling, detectors, display, data, tokens and integrations.',
  icon: 'sliders',
}

export const allNavItems: NavItem[] = [...navSections.flatMap((s) => s.items), settingsItem]

export const navItem = (id: NavId): NavItem | undefined => allNavItems.find((i) => i.id === id)

const tabNav: Record<RepoTab, NavId> = {
  overview: 'repos',
  pipelines: 'runs',
  prs: 'prs',
  insights: 'insights',
  failures: 'failures',
  logs: 'logs',
  trends: 'trends',
}

export const navIdOf = (r: Route): NavId => {
  switch (r.name) {
    case 'run':
      return 'runs'
    case 'pr':
      return 'prs'
    case 'alerting':
    case 'rules':
    case 'sinks':
      return 'alerting'
    case 'login':
    case 'setup':
      return 'overview'
    case 'repo':
      return tabNav[r.tab]
    case 'pick':
      return r.tab
    default:
      return r.name
  }
}

export const navRoute = (id: NavId): Route => {
  switch (id) {
    case 'runs':
      return { name: 'runs' }
    case 'prs':
      return { name: 'prs' }
    case 'insights':
    case 'failures':
    case 'logs':
    case 'trends':
      return { name: 'pick', tab: id }
    default:
      return { name: id }
  }
}

export const sectionOf = (id: NavId): string | undefined =>
  navSections.find((s) => s.items.some((i) => i.id === id))?.id
