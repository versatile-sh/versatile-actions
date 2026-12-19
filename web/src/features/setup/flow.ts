import { clock } from '../../lib/format'
import { isGithubName, type OwnerType, type SetupInfo, type SetupStateName } from './read'

export type OwnerDraft = { ownerType: OwnerType; owner: string }

/** The two steps a person walks through before GitHub; the third, finishing, is reached on the way back. */
export type ActiveStep = 'owner' | 'create'

export type StepId = ActiveStep | 'finish'
export type StepStatus = 'done' | 'current' | 'todo'
export type StepMark = { id: StepId; label: string; status: StepStatus }

const LABELS: Record<StepId, string> = {
  owner: 'Choose the owner',
  create: 'Create the GitHub App',
  finish: 'Finish',
}

const ORDER: StepId[] = ['owner', 'create', 'finish']

/** What the app asks GitHub for when the server did not list its permissions; it matches the manifest the server builds. */
export const APP_ACCESS = 'Read-only: Actions, Checks, Contents, Metadata, Pull requests, Members'

const LEVEL_LABEL: Record<string, string> = { read: 'Read', write: 'Write', admin: 'Admin' }

const permissionLabel = (name: string): string => {
  const words = name.replaceAll('_', ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

/** The access line for the permissions the server declared: "Read-only: A, B" when every one is read, otherwise one group per level; the static text when the server sent none. */
export const appAccess = (permissions: Record<string, string>): string => {
  const names = Object.keys(permissions).toSorted()
  if (names.length === 0) return APP_ACCESS
  const levels = ['read', 'write', 'admin'].filter((l) => names.some((n) => permissions[n] === l))
  const group = (level: string) =>
    names
      .filter((n) => permissions[n] === level)
      .map(permissionLabel)
      .join(', ')
  if (levels.length === 1 && levels[0] === 'read') return `Read-only: ${group('read')}`
  return levels.map((l) => `${LEVEL_LABEL[l]}: ${group(l)}`).join('; ')
}

/** The owner the form starts with: the organization the server is set up for, or a personal account when there is none. */
export const initialDraft = (org: string): OwnerDraft =>
  org ? { ownerType: 'org', owner: org } : { ownerType: 'user', owner: '' }

/** The draft after the owner type changed: an organization starts from the server's, a personal account from nothing. */
export const retype = (draft: OwnerDraft, type: OwnerType, org: string): OwnerDraft =>
  type === draft.ownerType ? draft : { ownerType: type, owner: type === 'org' ? org : '' }

/** What is wrong with the owner, or undefined when it can be sent; a personal account has no owner to check, GitHub uses the account signed in there. */
export const ownerProblem = ({ ownerType, owner }: OwnerDraft): string | undefined => {
  if (ownerType === 'user') return undefined
  const name = owner.trim()
  if (!name) return 'Enter the organization.'
  if (!isGithubName(name)) return 'Use letters, digits and single hyphens, up to 39 characters.'
  return undefined
}

/** The owner the create call sends: the organization, or nothing for a personal account. */
export const ownerToSend = ({ ownerType, owner }: OwnerDraft): string =>
  ownerType === 'org' ? owner.trim() : ''

type Stage = Pick<SetupInfo, 'state' | 'restartRequired'>

/** True when nothing is left: the app is installed and the server no longer has to restart. */
export const isFinished = ({ state, restartRequired }: Stage): boolean => state === 'done' && !restartRequired

/** The step the person is on: the server state wins once the app exists, otherwise the step they chose. */
export const currentStep = (state: SetupInfo['state'], chosen: ActiveStep): StepId =>
  state === 'needs_app' ? chosen : 'finish'

/** The three steps with their status for the progress bar; the last one is current until the setup is finished. */
export const stepMarks = (stage: Stage, chosen: ActiveStep): StepMark[] => {
  const now = ORDER.indexOf(currentStep(stage.state, chosen))
  const finished = isFinished(stage)
  return ORDER.map((id, i) => ({
    id,
    label: LABELS[id],
    status: finished || i < now ? 'done' : i === now ? 'current' : 'todo',
  }))
}

/** "Step 2 of 3: Create the GitHub App", or "Setup finished" once nothing is left. */
export const stepCaption = (marks: StepMark[]): string => {
  const at = marks.findIndex((m) => m.status === 'current')
  const mark = marks[at]
  return mark ? `Step ${at + 1} of ${marks.length}: ${mark.label}` : 'Setup finished'
}

/** When the link stops working, as a clock time, or an empty text when the server did not say. */
export const expiryNote = (expiresAt: string): string =>
  expiresAt ? `This setup link works until ${clock(expiresAt)}.` : ''

/** What the last press of Check again found: the same state, no answer, a server that is no longer in setup mode, or a link that ran out. */
export type CheckNote = 'unchanged' | 'unreachable' | 'restarted' | 'expired' | null

/** What a check of the setup state came back with; for a setup that is gone, whether the server answers its config as a normal server would. */
export type CheckResult =
  | { kind: 'answered'; state: SetupStateName }
  | { kind: 'gone'; serverRunning: boolean }
  | { kind: 'failed' }

/** The note a check leaves: a setup that is gone is a restart only when the normal server answers; otherwise the link has expired while the server stayed in setup mode. */
export const checkNoteOf = (before: SetupStateName, result: CheckResult): CheckNote => {
  switch (result.kind) {
    case 'answered':
      return result.state === before ? 'unchanged' : null
    case 'gone':
      return result.serverRunning ? 'restarted' : 'expired'
    default:
      return 'unreachable'
  }
}
