import { Suspense, type ReactNode } from 'react'
import { Boundary } from '../ui/Boundary'
import { CrashState } from '../ui/CrashState'
import type { AppConfig } from '../model/types'
import { loginRequired } from '../features/login/read'
import { OverviewPage } from '../features/overview/OverviewPage'
import { Shell } from '../shell/Shell'
import { ConfigProvider } from './config'
import { useCurrentRoute } from './hooks'
import {
  AlertingPage,
  CostPage,
  FlakyPage,
  FleetPrsPage,
  FleetRunsPage,
  LocalPage,
  LoginPage,
  PrPage,
  RepoPicker,
  RepoScope,
  ReposPage,
  RunPage,
  SettingsPage,
  SetupPage,
  FleetQueuePage,
} from './pages'
import { pageKey, useHash, type Route } from './route'
import { RouteFallback } from './RouteFallback'

/** The page a route opens; only an entity page carries a key, so a switch of repository keeps the scope mounted. */
export const Page = ({ route, mode }: { route: Route; mode: AppConfig['mode'] }) => {
  switch (route.name) {
    case 'overview':
      return <OverviewPage />
    case 'repos':
      return <ReposPage />
    case 'repo':
      return <RepoScope repo={route.repo} tab={route.tab} />
    case 'runs':
      return route.repo ? <RepoScope repo={route.repo} tab="pipelines" /> : <FleetRunsPage />
    case 'prs':
      return route.repo ? <RepoScope repo={route.repo} tab="prs" /> : <FleetPrsPage />
    case 'flaky':
      return <FlakyPage {...(route.repo ? { repo: route.repo } : {})} />
    case 'queue':
      return <FleetQueuePage {...(route.only ? { only: route.only } : {})} />
    case 'pick':
      return <RepoPicker tab={route.tab} />
    case 'run':
      return <RunPage key={pageKey(route)} route={route} mode={mode} />
    case 'pr':
      return <PrPage key={pageKey(route)} route={route} />
    case 'local':
      return <LocalPage />
    case 'cost':
      return <CostPage />
    case 'alerting':
      return <AlertingPage tab={route.tab ?? 'rules'} />
    case 'settings':
      return <SettingsPage tab={route.tab ?? 'general'} />
    default:
      return null
  }
}

const crash = ({ error, reset }: { error: unknown; reset: () => void }) => (
  <CrashState error={error} onRetry={reset} />
)

const Standalone = ({ config, hash, children }: { config: AppConfig; hash: string; children: ReactNode }) => (
  <ConfigProvider value={config}>
    <Boundary fallback={crash} resetKey={hash}>
      <Suspense fallback={<RouteFallback />}>{children}</Suspense>
    </Boundary>
  </ConfigProvider>
)

export const App = ({ config }: { config: AppConfig }) => {
  const hash = useHash()
  const route = useCurrentRoute()
  if (route.name === 'setup')
    return (
      <Standalone config={config} hash={hash}>
        <SetupPage
          {...(route.token ? { token: route.token } : {})}
          {...(route.error ? { error: route.error } : {})}
        />
      </Standalone>
    )
  if (route.name === 'login' || loginRequired(config))
    return (
      <Standalone config={config} hash={hash}>
        <LoginPage {...(route.name === 'login' && route.error ? { error: route.error } : {})} />
      </Standalone>
    )
  return (
    <ConfigProvider value={config}>
      <Shell>
        <Boundary fallback={crash} resetKey={hash}>
          <Suspense fallback={<RouteFallback />}>
            <Page route={route} mode={config.mode} />
          </Suspense>
        </Boundary>
      </Shell>
    </ConfigProvider>
  )
}
