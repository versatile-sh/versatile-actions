import { parseRoute } from '../../app/route'
import type { AppConfig } from '../../model/types'

const SETUP_CONFIG: AppConfig = { mode: 'server', repos: [] }

/** The config to boot with when `GET /api/config` failed on a setup link: a server with nothing configured yet, so the setup page can say what is wrong itself. */
export const setupFallback = (hash: string): AppConfig | null =>
  parseRoute(hash).name === 'setup' ? SETUP_CONFIG : null
