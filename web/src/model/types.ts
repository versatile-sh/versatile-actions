export type Status = 'queued' | 'waiting' | 'in_progress' | 'completed' | 'pending'
export type Conclusion = '' | 'success' | 'failure' | 'cancelled' | 'skipped' | 'timed_out' | 'neutral'
export type Severity = 'critical' | 'high' | 'medium' | 'low' | 'info'

export type RunRef = { provider: string; repo: string; id: number; attempt: number }

export type Step = {
  number: number
  name: string
  status: Status
  conclusion?: Conclusion
  started_at?: string | null
  completed_at?: string | null
}

export type Job = {
  id: number
  name: string
  group?: string
  index?: number
  status: Status
  conclusion?: Conclusion
  labels?: string[]
  runner_name?: string
  os?: string
  timeout_minutes?: number
  created_at: string
  started_at?: string | null
  completed_at?: string | null
  url?: string
}

export type Run = RunRef & {
  workflow: string
  workflow_path?: string
  event?: string
  branch?: string
  sha?: string
  title?: string
  actor?: string
  url?: string
  status: Status
  conclusion?: Conclusion
  created_at: string
  started_at?: string | null
  completed_at?: string | null
}

export type TestProgress = { runner: string; done: number; total: number; failed: number; current?: string }

export type Sample = {
  job_id: number
  seq: number
  t: string
  cores: number
  cpu_pct: number
  cpu_iowait: number
  load1: number
  mem_total: number
  mem_used: number
  disk_read_bps: number
  disk_write_bps: number
  disk_free: number
  net_rx_bps: number
  net_tx_bps: number
  psi_cpu: number
  psi_memory: number
  psi_io: number
  oom_kills: number
  top?: { name: string; cpu_pct: number; rss: number }[]
  progress?: TestProgress
  step?: string
}

export type ProgressLevel = 'measured' | 'estimated' | 'indeterminate' | 'done'
export type StepProgress = { level: ProgressLevel; pct: number; basis: string; eta_s: number }
export type Saturation = '' | 'cpu' | 'memory' | 'io'

export type Footprint = {
  samples: number
  cpu_avg: number
  cpu_p95: number
  mem_peak: number
  mem_peak_pct: number
  iowait_avg: number
  psi_cpu_max: number
  psi_mem_max: number
  psi_io_max: number
  saturation?: Saturation
}

export type TrendVerdict = 'better' | 'worse' | 'same' | 'unknown'
export type Trend = {
  n: number
  p50_s: number
  p90_s: number
  delta_s: number
  delta_pct: number
  verdict: TrendVerdict
}

export type StepKind =
  | 'setup'
  | 'checkout'
  | 'cache'
  | 'install'
  | 'build'
  | 'test'
  | 'lint'
  | 'upload'
  | 'other'

export type StepView = Step & {
  duration_s: number
  pct_of_job: number
  kind: StepKind
  progress?: StepProgress
  trend?: Trend
  footprint?: Footprint
}

export type JobView = Job & {
  queue_s: number
  duration_s: number
  offset_s: number
  critical: boolean
  billed_min: number
  progress?: StepProgress
  trend?: Trend
  footprint?: Footprint
  step_views: StepView[] | null
}

export type ShardSet = {
  group: string
  job_ids: number[]
  duration_s: number[]
  mean_s: number
  max_s: number
  ratio: number
  cv: number
  ideal_s: number
  balanced: boolean
}

export type Metric = { v: number; u: string }

export type Finding = {
  id: string
  detector: string
  target: string
  job_id?: number
  step?: number
  title: string
  severity: Severity
  confidence: string
  provisional: boolean
  vs: string
  rule?: string
  evidence: Record<string, Metric>
  savings: { seconds: number | null; usd: number | null; method?: string }
  action: { kind: string; text: string }
  untrusted?: Record<string, string>
  source?: 'rule' | 'external'
}

export type Analysis = {
  schema: string
  run: RunRef
  url?: string
  status: Status
  totals: {
    wall_s: number
    runner_s: number
    queue_s: number
    billed_min: Record<string, number> | null
    cost_usd: number | null
    saved_s: number | null
    saved_usd: number | null
    critical_path: number[] | null
  }
  coverage: { sources: string[] | null; skipped: { id: string; reason: string }[] | null }
  findings: Finding[] | null
  engine: string
  at: string
}

export type RunView = {
  run: Run
  jobs: JobView[] | null
  shards: ShardSet[] | null
  analysis: Analysis
  trend?: Trend
  elapsed_s: number
  eta_s: number
  has_samples: boolean
  rev: number
  at: string
}

export type RefClass = 'default' | 'pr' | 'other'

export type RunSummary = RunRef & {
  workflow: string
  branch?: string
  event?: string
  ref_class?: RefClass
  title?: string
  actor?: string
  url?: string
  status: Status
  conclusion?: Conclusion
  created_at: string
  duration_s: number
  queue_s?: number
  jobs_done: number
  jobs_total: number
  findings: number
  top_severity?: Severity | ''
  trend?: Trend
  cost_usd?: number | null
}

export type TrendPoint = { run_id: number; created_at: string; duration_s: number; conclusion: string }

export type Mode = 'local' | 'server' | 'demo'

export type ExportsConfig = {
  prometheus?: boolean
  otlp?: boolean
  since?: string
  observed?: number
  grafana_url?: string
}

export type JobStat = {
  repo: string
  workflow: string
  job: string
  runs: number
  failed: number
  cancelled: number
  p50_s: number
  p95_s: number
  queue_p50_s: number
  billed_min: number
}

export type RunnerStat = {
  runner: string
  os: string
  jobs: number
  runner_s: number
  billed_min: number
  cost_usd: number | null
  queue_p50_s: number
}

export type StatsCoverage = {
  runs_considered: number
  runs_analysed: number
  runs_failed: number
  truncated: boolean
}

export type StatsReport = { jobs: JobStat[]; runners: RunnerStat[]; coverage: StatsCoverage }

export type QueueKind = 'github-hosted' | 'larger' | 'self-hosted' | 'arc'

export type QueueGroup = {
  label: string
  kind: QueueKind
  jobs: number
  wait_p50_s: number
  wait_p95_s: number
  wait_max_s: number
  exec_p50_s: number
  exec_p95_s: number
}

export type QueueRepo = {
  repo: string
  jobs: number
  wait_p50_s: number
  wait_p95_s: number
  wait_max_s: number
}

export type SaturationSeries = {
  label: string
  kind: QueueKind
  peak_running: number
  peak_waiting: number
  running: number[]
  waiting: number[]
  runners_online: number | null
  runners_busy: number | null
}

export type QueueSaturation = {
  since: string
  until: string
  bucket_s: number
  series: SaturationSeries[]
  runners_online: number | null
}

export type QueueReport = {
  labels: QueueGroup[]
  repos: QueueRepo[]
  saturation: QueueSaturation
  skipped: { unstarted: number; invalid: number }
  runners: { read: number; unavailable: number; reason?: string }
  coverage: StatsCoverage
}

export type AppConfig = {
  mode: Mode
  repos: string[]
  exports?: ExportsConfig
  sampler?: boolean
  preferences?: boolean
  user?: string | null
  org?: string
  empty_reason?: string
  linked?: boolean
  roles?: string[]
  providers?: { id: string; kind: string; display_name: string; login_url: string }[]
  features?: Partial<Record<'prs' | 'logs' | 'diagnosis' | 'graph' | 'ai', boolean>>
  version?: string
}

export type LiveEvent<T = unknown> = {
  seq: number
  rev: number
  t: string
  type: string
  run?: RunRef
  data: T
}
