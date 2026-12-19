import { isSettingsSection, type RepoTab, type Route, type SettingsSection } from '../../app/route'

export type TourId = 'home' | 'run'

export type PageHelp = {
  title: string
  summary: string
  panels: { name: string; text: string }[]
  reading?: string
  tour?: TourId
}

export type HelpKey =
  | Exclude<Route['name'], 'repo' | 'runs' | 'pick' | 'rules' | 'sinks'>
  | SettingsSection
  | `repo-${RepoTab}`

/** The help entry that explains a route; each repository tab has its own. */
export const helpKeyOf = (route: Route): HelpKey => {
  switch (route.name) {
    case 'repo':
      return `repo-${route.tab}`
    case 'runs':
      return 'repo-pipelines'
    case 'pick':
      return `repo-${route.tab}`
    case 'prs':
      return route.repo ? 'repo-prs' : 'prs'
    case 'rules':
    case 'sinks':
      return 'alerting'
    case 'settings':
      return route.tab && isSettingsSection(route.tab) ? route.tab : 'settings'
    default:
      return route.name
  }
}

export const PAGE_HELP: Record<HelpKey, PageHelp> = {
  overview: {
    title: 'Home',
    summary: 'A snapshot of every followed repository over the time range chosen in the top bar.',
    panels: [
      {
        name: 'Tiles',
        text: 'Runs, failure rate, median duration, queue time and estimated cost for the range. The failure rate counts finished runs only.',
      },
      {
        name: 'Needs attention',
        text: 'The newest failed or timed-out runs, and the slowest pipelines ranked by the median duration of their finished runs.',
      },
      {
        name: 'Workspace',
        text: 'The panels set under dashboard.panels in the configuration: repository health, pull requests, recent runs and trends.',
      },
    ],
    reading:
      'A red failure rate or a slow pipeline is a lead, not a verdict: open the run and read its insights, which compare the run with its own history.',
    tour: 'home',
  },
  repos: {
    title: 'Repositories',
    summary: 'The followed repositories, worst health first.',
    panels: [
      {
        name: 'Health',
        text: 'Failing, attention or healthy, worked out from the recent runs of each repository.',
      },
      {
        name: 'Success rate and duration',
        text: 'Success rate over 7 days and the median duration, with how it moved against the week before.',
      },
      { name: 'Last run', text: 'The newest run of each repository. Click it to open the run.' },
    ],
  },
  'repo-overview': {
    title: 'Repository overview',
    summary: 'One repository at a glance over the time range chosen in the top bar.',
    panels: [
      {
        name: 'Tiles',
        text: 'Runs, failure rate, median duration and estimated cost of this repository for the range.',
      },
      {
        name: 'Recent runs',
        text: 'The newest runs of this repository. Open one to read its jobs and steps.',
      },
    ],
  },
  'repo-pipelines': {
    title: 'Pipelines',
    summary: 'The workflow runs of one repository, newest first, updated live.',
    panels: [
      {
        name: 'Runs',
        text: 'Status, duration, the trend against earlier runs of the same workflow, jobs done and findings. Filter by status or search by title.',
      },
      {
        name: 'Trend',
        text: 'Durations of the last runs as bars with the median as a line. Bars over 10% above the median are marked slow; failed runs are marked red.',
      },
    ],
    reading:
      'Better or worse is the duration of a run against the median of earlier comparable runs. It needs a few completed runs before it says anything.',
  },
  run: {
    title: 'Run',
    summary: 'One workflow run with its jobs, steps and findings, updated live while it runs.',
    panels: [
      {
        name: 'Summary',
        text: 'Wall time, queue, runner time and billed minutes; with the sampler, CPU, memory and disk; the jobs; the top insights.',
      },
      {
        name: 'Pipeline',
        text: 'The jobs on one time axis, with the critical path marked, queue time optional and a detail panel for the job you pick.',
      },
      {
        name: 'Jobs',
        text: 'Steps with duration, share of the job, trend against history and, with the sampler, the footprint of each step.',
      },
      { name: 'Insights', text: 'Findings grouped as fix first, worth a look and good to know.' },
      {
        name: 'Failures',
        text: 'Failures cut out of the job logs, with a hint to reproduce each, and the raw log.',
      },
      { name: 'Shards', text: 'Only for matrix groups: the slowest shard against an even split.' },
    ],
    reading:
      'Wall time runs from the first start to the last end. Runner time adds every job, so it is larger when jobs run in parallel. Each insight states where the run is now, where it could be (ideal) and the action to take.',
    tour: 'run',
  },
  prs: {
    title: 'Pull requests',
    summary: 'Every open pull request of the followed repositories, most recently updated first.',
    panels: [
      {
        name: 'Pull requests',
        text: 'Each with its repository, author, branch and the state of its checks. Search by title, repository or author; select one to open it.',
      },
    ],
    reading: 'A repository that fails to load is named above the list; the others still show.',
  },
  flaky: {
    title: 'Flaky tests',
    summary:
      'Tests that failed and passed on the same commit, flakiest first, across the organization or for one repository.',
    panels: [
      {
        name: 'Flaky tests',
        text: 'The flip rate is the share of commits a test ran on where it both failed and passed. Open the history to see every run, and quarantine a test with a reason.',
      },
      {
        name: 'Quarantined',
        text: 'Tests an admin set aside. Their failures show apart in the diagnosis and raise no finding or alert.',
      },
    ],
    reading:
      'The ranking reads the JUnit reports of recent runs, so a repository that uploads none shows nothing. Quarantine hides a failure from alerts, it does not fix the test.',
  },
  'repo-prs': {
    title: 'Pull requests',
    summary: 'Pull requests of one repository with the state of their checks.',
    panels: [
      {
        name: 'Pull requests',
        text: 'Each with the state of its checks, wall time and resources. Switch between open and finished ones.',
      },
      { name: 'Stats', text: 'How checks behave across the listed pull requests.' },
    ],
  },
  pr: {
    title: 'Pull request',
    summary: 'The workflows, top findings and failing checks of one pull request.',
    panels: [
      { name: 'Workflows', text: 'Every workflow run on the head commit.' },
      {
        name: 'Findings and failing checks',
        text: 'What the latest runs found and which finished checks failed.',
      },
    ],
  },
  'repo-insights': {
    title: 'Insights',
    summary: 'Findings of every detector across runs, grouped, with the time they could save.',
    panels: [
      {
        name: 'Findings by detector',
        text: 'Each detector with its findings across runs: severity, where it happened, how often and how it is moving.',
      },
      {
        name: 'Savings by detector',
        text: 'The time the findings could recover if fixed. Unknown savings stay blank.',
      },
    ],
    reading:
      'A saving is an estimate of what you would recover, not a measurement. Fix the critical and high ones first.',
  },
  'repo-failures': {
    title: 'Failures',
    summary: 'Failed runs and what went wrong, diagnosed from their logs.',
    panels: [
      { name: 'Recent failures', text: 'The newest failed and timed-out runs of the followed repositories.' },
      {
        name: 'Diagnosis',
        text: 'The cause cut out of the logs, by kind: test, lint, build, timeout, infra, dependency, permission or gate.',
      },
    ],
  },
  'repo-logs': {
    title: 'Logs explorer',
    summary: 'Search log lines by text and by field.',
    panels: [
      {
        name: 'Query bar',
        text: 'Free text plus fields such as repo, workflow, job, step, level and run. Prefix a field with minus to exclude it. Example: job:build -level:info timeout.',
      },
      { name: 'Histogram', text: 'Matching lines over time, with the share that are errors.' },
      {
        name: 'Facets',
        text: 'The most frequent values of each field. Click one to add or remove it from the query.',
      },
    ],
  },
  'repo-trends': {
    title: 'Trends',
    summary: 'How duration and failures move over the time range.',
    panels: [
      { name: 'Duration', text: 'The run durations of each followed repository over the range.' },
      { name: 'Median duration by workflow', text: 'Which pipelines are slowest at the median.' },
      { name: 'Failure rate', text: 'The share of finished runs that failed, by day.' },
    ],
  },
  queue: {
    title: 'Queue time',
    summary: 'How long jobs wait for a runner, and how full each runner pool is, across every repository.',
    panels: [
      {
        name: 'Queue wait',
        text: 'The p50 and p95 wait for a runner per runner label, next to how long the jobs then ran.',
      },
      { name: 'Queue wait by repository', text: 'The same wait per repository, slowest first.' },
      {
        name: 'Runner saturation',
        text: 'Peak running and waiting jobs over the range per label, and the busy and online self-hosted runners when the token can list them.',
      },
    ],
  },
  local: {
    title: 'Local runs',
    summary: 'Commands you ran on this machine with mitoshi run.',
    panels: [
      {
        name: 'One panel per directory',
        text: 'Each is a repository named local/<name> with the same step timings, runner samples and better or worse as a GitHub run.',
      },
    ],
    reading: 'Nothing leaves 127.0.0.1. Runs are kept in ~/.local/state/mitoshi unless you pass --store.',
  },
  cost: {
    title: 'CI cost',
    summary:
      'Billable minutes and cost of the completed runs in the time range, from the price table in Settings. It reports spend; it does not claim any saving.',
    panels: [
      {
        name: 'Tiles',
        text: 'Hosted cost, billable minutes (each job rounded up to a whole minute, times the multiplier of its runner class), self-hosted minutes and the total.',
      },
      {
        name: 'By repository, workflow and runner class',
        text: 'The same numbers rolled up three ways, costliest first. Self-hosted minutes have their own column and runner class.',
      },
      {
        name: 'Top cost drivers',
        text: 'The jobs that spend the most, with matrix expansions counted as one job.',
      },
      { name: 'Daily trend', text: 'Cost and billable minutes per UTC day of the runs counted.' },
    ],
    reading:
      'Numbers come from the newest completed runs of the range, so a note under the panels says when the scan was cut. Money is exact to a millionth of a dollar and rounds only on screen.',
  },
  alerting: {
    title: 'Alerting',
    summary: 'The detector rules, where findings are sent and the limits that raise them.',
    panels: [
      { name: 'Rules', text: 'Each rule with its severity and the limit that raises it.' },
      { name: 'Sinks', text: 'Each sink with the host of its URL only; secrets are never shown.' },
      { name: 'Thresholds', text: 'The limits a run is compared against before a finding is raised.' },
    ],
  },
  access: {
    title: 'Access',
    summary: 'Who may read which repository (team server, administrators).',
    panels: [
      { name: 'Roles', text: 'The roles the policy defines.' },
      {
        name: 'Rules',
        text: 'Which role may do what on which repository. Without a rule every request is denied.',
      },
    ],
  },
  audit: {
    title: 'Audit log',
    summary: 'Who read what and who signed in (team server, administrators).',
    panels: [
      { name: 'Events', text: 'Decisions and sign-ins, newest first. Search by text or pick a kind.' },
    ],
  },
  settings: {
    title: 'Settings',
    summary:
      'How this server is configured and what it reports about itself. Integrations and, for administrators, Access, Audit log, Policy and Compliance are tabs of this page.',
    panels: [
      { name: 'Session', text: 'Your mode, user, GitHub link and whether the sampler is on.' },
      { name: 'Followed repositories', text: 'The repositories this server polls or receives webhooks for.' },
      {
        name: 'Detector thresholds',
        text: 'The limits a run is compared against before a finding is raised.',
      },
      {
        name: 'Assistant',
        text: "Administrators only, and only when the operator turned the assistant on: the operator ceiling, and this organization's opt-in, model, data classes, budgets and retention.",
      },
    ],
  },
  policy: {
    title: 'Policy',
    summary: 'The access policy of this server: roles and the rules that grant them.',
    panels: [
      {
        name: 'Rules',
        text: 'Which role may do what on which repository. Without a rule every request is denied.',
      },
    ],
  },
  compliance: {
    title: 'Compliance',
    summary: 'The controls that apply to this server and whether each one holds.',
    panels: [{ name: 'Controls', text: 'Each control with its current status and the evidence behind it.' }],
  },
  integrations: {
    title: 'Integrations',
    summary: 'The outside services this server talks to and their health.',
    panels: [
      {
        name: 'Services',
        text: 'One card per integration with its status and one key number. Select a card to open its details, setup snippets and settings.',
      },
    ],
  },
  login: {
    title: 'Sign in',
    summary: 'Sign in with a provider configured on this server.',
    panels: [
      { name: 'Providers', text: 'Each button starts the sign-in of one configured identity provider.' },
    ],
  },
  setup: {
    title: 'Set up Mitoshi',
    summary: 'Create the GitHub App that signs people in, in three steps, from the link the server printed.',
    panels: [
      { name: 'Owner', text: 'The organization or personal account that owns the GitHub App.' },
      {
        name: 'Create the GitHub App',
        text: 'Sends GitHub a ready-made app request that you approve there; the app key is stored on the server and never shown.',
      },
      { name: 'Finish', text: 'Install the app, restart the server, then check again and sign in.' },
    ],
  },
}
