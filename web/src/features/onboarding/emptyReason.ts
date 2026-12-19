import type { AppConfig } from '../../model/types'

export const emptyReasons = ['signed_out', 'no_github_access', 'nothing_followed', 'not_linked'] as const
/** Why a team server lists no repository for this person, as `GET /api/config` reports it. */
export type EmptyReason = (typeof emptyReasons)[number]

/** The reason the server gave, or null for none or one this build does not know (the generic empty state then applies). */
export const emptyReasonOf = (config: Pick<AppConfig, 'empty_reason'>): EmptyReason | null =>
  emptyReasons.find((r) => r === config.empty_reason) ?? null
