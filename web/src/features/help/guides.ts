import type { HelpKey } from './pageHelp'

export type GuideEntry = { slug: string; title: string }

export const GUIDES: GuideEntry[] = [
  { slug: '01-what-is-mitoshi', title: 'What is Mitoshi' },
  { slug: '02-quick-start-local', title: 'Quick start (local)' },
  { slug: '03-the-portal', title: 'The portal' },
  { slug: '04-sampler-action', title: 'The sampler action' },
  { slug: '05-local-runs', title: 'Local runs' },
  { slug: '06-team-server', title: 'Team server' },
  { slug: '07-auth-and-access', title: 'Authentication and access' },
  { slug: '08-configuration', title: 'Configuration' },
  { slug: '09-detectors-and-diagnosis', title: 'Detectors and diagnosis' },
  { slug: '10-cli-tui-mcp', title: 'CLI, TUI and MCP' },
  { slug: '11-api', title: 'HTTP API' },
  { slug: '12-security-and-verification', title: 'Security and verification' },
  { slug: '13-troubleshooting', title: 'Troubleshooting' },
  { slug: '14-concepts', title: 'Concepts' },
  { slug: '15-agents', title: 'Agents and MCP' },
  { slug: '16-releases', title: 'Releases' },
  { slug: '17-agent-task-guides', title: 'Agent task guides' },
  { slug: '18-ai-assistant', title: 'AI assistant' },
  { slug: '19-enterprise', title: 'Mitoshi for enterprise' },
  { slug: '20-quick-start-team', title: 'Quick start (team)' },
  { slug: '21-alerting', title: 'Alerting' },
  { slug: '22-data-sources', title: 'Data sources and integrations' },
  { slug: '23-settings', title: 'Settings' },
  { slug: '24-faq', title: 'FAQ' },
  { slug: '25-ci-cost', title: 'CI cost' },
  { slug: '26-vtc', title: 'vtc' },
]

export const guideTitle = (slug: string): string => GUIDES.find((g) => g.slug === slug)?.title ?? slug

const forRoute: Record<HelpKey, string> = {
  overview: '03-the-portal',
  repos: '03-the-portal',
  'repo-overview': '03-the-portal',
  'repo-pipelines': '03-the-portal',
  run: '09-detectors-and-diagnosis',
  prs: '03-the-portal',
  'repo-prs': '03-the-portal',
  pr: '03-the-portal',
  flaky: '09-detectors-and-diagnosis',
  'repo-insights': '09-detectors-and-diagnosis',
  'repo-failures': '09-detectors-and-diagnosis',
  'repo-logs': '03-the-portal',
  'repo-trends': '03-the-portal',
  queue: '03-the-portal',
  local: '05-local-runs',
  cost: '25-ci-cost',
  alerting: '21-alerting',
  access: '07-auth-and-access',
  audit: '07-auth-and-access',
  settings: '23-settings',
  policy: '07-auth-and-access',
  compliance: '12-security-and-verification',
  integrations: '22-data-sources',
  login: '07-auth-and-access',
  setup: '20-quick-start-team',
}

export const guideForRoute = (route: HelpKey): string => forRoute[route]

const sources = import.meta.glob('../../../../docs/guide/*.md', { query: '?raw', import: 'default' })

const loaders = new Map<string, () => Promise<unknown>>(
  Object.entries(sources).map(([path, load]) => [/([^/]+)\.md$/.exec(path)?.[1] ?? path, load]),
)

export const bundledSlugs = (): string[] => [...loaders.keys()]

/** Loads one bundled guide page as raw Markdown; each page is its own lazy chunk. */
export const loadGuide = async (slug: string): Promise<string> => {
  const load = loaders.get(slug)
  if (!load) throw new Error(`No guide named ${slug}`)
  const raw = await load()
  if (typeof raw !== 'string') throw new Error(`Guide ${slug} is not text`)
  return raw
}
