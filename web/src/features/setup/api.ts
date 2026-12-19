import type { FetchBaseQueryError } from '@reduxjs/toolkit/query'
import { api, currentTransport } from '../../api/api'
import { detectMode } from '../../api/transport'
import {
  readManifestHandoff,
  readSetupInfo,
  type ManifestHandoff,
  type OwnerType,
  type SetupInfo,
} from './read'

/** `GET`: where the server is in the first-run setup; answers with the setup state for the token on the link. */
export const SETUP_STATE_PATH = 'setup'

/** `POST`: asks the server for the GitHub App manifest of the chosen owner. */
export const SETUP_MANIFEST_PATH = 'api/setup/manifest'

const DEMO_STATE_PATH = 'demo/setup.json'

export type ManifestRequest = { token: string; ownerType: OwnerType; owner: string }

type Outcome<T> = { data: T } | { error: FetchBaseQueryError }

type Init = { method: 'GET' | 'POST'; headers?: Record<string, string>; body?: string }

const exchange = async <T>(
  url: string,
  init: Init,
  read: (body: unknown) => T | null,
): Promise<Outcome<T>> => {
  let res: Response
  try {
    res = await fetch(url, {
      credentials: 'same-origin',
      cache: 'no-store',
      ...init,
      headers: { accept: 'application/json', ...init.headers },
    })
  } catch {
    return { error: { status: 'FETCH_ERROR', error: 'The request got no answer.' } }
  }
  const body: unknown = await res.json().catch(() => null)
  if (!res.ok) return { error: { status: res.status, data: body } }
  const value = read(body)
  return value === null
    ? {
        error: { status: 'PARSING_ERROR', originalStatus: res.status, data: '', error: 'Unexpected answer.' },
      }
    : { data: value }
}

const setupApi = api.injectEndpoints({
  endpoints: (b) => ({
    setupInfo: b.query<SetupInfo, { token: string }>({
      queryFn: ({ token }) => {
        const url =
          currentTransport().mode === 'demo'
            ? DEMO_STATE_PATH
            : `${SETUP_STATE_PATH}?${new URLSearchParams({ token })}`
        return exchange(url, { method: 'GET' }, readSetupInfo)
      },
    }),
    createManifest: b.mutation<ManifestHandoff, ManifestRequest>({
      queryFn: ({ token, ownerType, owner }) =>
        exchange(
          SETUP_MANIFEST_PATH,
          {
            method: 'POST',
            headers: { 'content-type': 'application/json' },
            body: JSON.stringify({ token, owner_type: ownerType, owner }),
          },
          readManifestHandoff,
        ),
    }),
  }),
})

export const { useSetupInfoQuery, useCreateManifestMutation } = setupApi

/** True when the server answers its config the way a normal server does, which is how a setup server that restarted shows itself. */
export const serverRunning = (): Promise<boolean> =>
  detectMode().then(
    () => true,
    () => false,
  )
