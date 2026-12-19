import { isPlainRecord, isRecord } from '../../lib/record'
import { own } from '../../lib/own'
import { safeHref } from '../../lib/safeHref'
import { listOrgs } from '../../lib/workspace'
import { str } from '../../model/read'

export const setupStates = ['needs_app', 'app_created', 'done'] as const
/** Where the server is in the first-run setup: no app yet, the app stored but the server not restarted, or finished. */
export type SetupStateName = (typeof setupStates)[number]

export const ownerTypes = ['org', 'user'] as const
export type OwnerType = (typeof ownerTypes)[number]

/** What the setup page shows of `GET /setup`; only these fields are kept, so nothing else the server sends can reach the screen. */
export type SetupInfo = {
  state: SetupStateName
  publicUrl: string
  org: string
  orgs: string[]
  permissions: Record<string, string>
  installUrl: string
  restartRequired: boolean
  expiresAt: string
}

/** The address GitHub receives the manifest at, and the manifest as the JSON string the form field carries. */
export type ManifestHandoff = { postUrl: string; manifest: string }

const LOOPBACK = new Set(['localhost', '127.0.0.1', '[::1]'])

const isSetupState = (v: unknown): v is SetupStateName => setupStates.some((s) => s === v)

const instantOf = (v: unknown): string => {
  const text = str(v)
  return text && !Number.isNaN(Date.parse(text)) ? text : ''
}

const PERMISSION_LEVELS = new Set(['read', 'write', 'admin'])

const readPermissions = (v: unknown): Record<string, string> => {
  if (!isPlainRecord(v)) return {}
  const out: Record<string, string> = {}
  for (const [name, level] of Object.entries(v)) {
    if (/^[a-z][a-z_]{0,40}$/.test(name) && typeof level === 'string' && PERMISSION_LEVELS.has(level)) {
      out[name] = level
    }
  }
  return out
}

/** Narrows the body of `GET /setup`; null when the state is unknown, so an unexpected answer is an error and not a blank page. The server lists several organizations as one comma separated text. */
export const readSetupInfo = (body: unknown): SetupInfo | null => {
  if (!isPlainRecord(body)) return null
  const state = body['state']
  if (!isSetupState(state)) return null
  const orgs = listOrgs(str(body['org']))
  return {
    state,
    publicUrl: safeHref(str(body['public_url'])) ?? '',
    org: orgs[0] ?? '',
    orgs,
    permissions: readPermissions(body['permissions']),
    installUrl: safeHref(str(body['install_url'])) ?? '',
    restartRequired: body['restart_required'] === true,
    expiresAt: instantOf(body['expires_at']),
  }
}

const isSecurePost = (url: string): boolean => {
  const { protocol, hostname } = new URL(url)
  return protocol === 'https:' || (protocol === 'http:' && LOOPBACK.has(hostname))
}

const manifestText = (v: unknown): string => {
  if (typeof v === 'string') return v.trim()
  return isPlainRecord(v) ? JSON.stringify(v) : ''
}

/** Narrows the body of `POST /api/setup/manifest`; the manifest may arrive as a JSON string or as an object, and the address must be https (http only for loopback). */
export const readManifestHandoff = (body: unknown): ManifestHandoff | null => {
  if (!isPlainRecord(body)) return null
  const postUrl = safeHref(str(body['post_url']))
  const manifest = manifestText(body['manifest'])
  if (!postUrl || !manifest || !isSecurePost(postUrl)) return null
  return { postUrl, manifest }
}

export type SetupFailure = 'expired' | 'unreachable' | 'other'

const EXPIRED_STATUS = new Set([401, 403, 404, 410])

const statusOf = (error: unknown): unknown => (isRecord(error) ? error['status'] : undefined)

/** Sorts a failed setup call: the link is refused or expired, the server did not answer, or anything else. */
export const failureOf = (error: unknown): SetupFailure => {
  const status = statusOf(error)
  if (status === 'FETCH_ERROR') return 'unreachable'
  return typeof status === 'number' && EXPIRED_STATUS.has(status) ? 'expired' : 'other'
}

/** True when a failed status call means the link opens no setup: refused, expired, or answered by a server that is not in setup mode (it sent something that is not the setup). */
export const setupGone = (error: unknown): boolean =>
  failureOf(error) === 'expired' || statusOf(error) === 'PARSING_ERROR'

const errorText: Record<string, string> = {
  github_refused:
    'GitHub did not create the app. Approve the request on GitHub, or pick another owner and try again.',
  invalid_state: 'The return from GitHub did not match this setup. Start again from the first step.',
  exchange_failed:
    'GitHub created the app, but Mitoshi could not read it back. Try again; if it persists, check the server log.',
}

/** The text for an error code the server put on the setup URL; null for no code, a generic line for an unknown one. */
export const setupErrorText = (code: string | undefined): string | null => {
  if (!code) return null
  return own(errorText, code) ?? 'Setup did not finish. Try again.'
}

const OWNER_NAME = /^[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}$/

/** A GitHub organization or user name: letters, digits and single inner hyphens, up to 39 characters. */
export const isGithubName = (name: string): boolean => OWNER_NAME.test(name)
