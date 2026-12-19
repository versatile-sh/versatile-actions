import type { FormEvent, ReactNode } from 'react'
import {
  Banner,
  Button,
  ErrorState,
  KeyValueList,
  LinkButton,
  Segmented,
  Skeleton,
  TextField,
} from '../../ui'
import type { KeyValueItem } from '../../ui'
import { Logo, Wordmark } from '../../shell/Logo'
import { GuidedEmpty } from '../onboarding/empty'
import {
  appAccess,
  expiryNote,
  isFinished,
  ownerProblem,
  stepCaption,
  stepMarks,
  type ActiveStep,
  type CheckNote,
  type OwnerDraft,
  type StepMark,
} from './flow'
import type { OwnerType, SetupInfo } from './read'
import '../login/login.css'
import './setup.css'

/** What the Create button is doing: nothing, asking the server for the manifest, or handing it to GitHub. */
export type Handoff = 'idle' | 'preparing' | 'opening'

export type ReadyProps = {
  info: SetupInfo
  step: ActiveStep
  draft: OwnerDraft
  showErrors: boolean
  notice: string | null
  handoff: Handoff
  createError: unknown
  moved: boolean
  checking: boolean
  checkNote: CheckNote
  onType: (type: OwnerType) => void
  onOwner: (owner: string) => void
  onNext: () => void
  onBack: () => void
  onCreate: () => void
  onCheck: () => void
}

export type SetupViewProps =
  | { kind: 'loading' }
  | { kind: 'link'; problem: 'missing' | 'expired' }
  | { kind: 'failed'; error: unknown; onRetry: () => void }
  | ({ kind: 'ready' } & ReadyProps)

const focusNode = (el: HTMLElement | null): void => el?.focus()

const Progress = ({ marks }: { marks: StepMark[] | null }) => (
  <div className="ghs-progress" aria-hidden={marks ? undefined : true} data-idle={marks ? undefined : ''}>
    <ol className="ghs-bars" aria-label="Setup steps">
      {(marks ?? []).map((m) => (
        <li
          key={m.id}
          className={`ghs-bar is-${m.status}`}
          {...(m.status === 'current' ? { 'aria-current': 'step' as const } : {})}
        >
          <span className="visually-hidden">
            {m.label}
            {m.status === 'done' ? ' (done)' : ''}
          </span>
        </li>
      ))}
      {marks ? null : (
        <>
          <li className="ghs-bar is-todo" />
          <li className="ghs-bar is-todo" />
          <li className="ghs-bar is-todo" />
        </>
      )}
    </ol>
    <p className="ghs-caption">{marks ? stepCaption(marks) : '\u00a0'}</p>
  </div>
)

type FrameProps = { marks: StepMark[] | null; foot?: string; children: ReactNode }

const Frame = ({ marks, foot = '', children }: FrameProps) => (
  <main className="lg-page">
    <section className="lg-card ghs-card" aria-labelledby="ghs-title">
      <header className="login-head">
        <Logo size={40} />
        <Wordmark />
      </header>
      <h1 id="ghs-title" className="lg-title">
        Set up Mitoshi
      </h1>
      <Progress marks={marks} />
      <div className="ghs-body">{children}</div>
      <p className="ghs-foot">{foot || '\u00a0'}</p>
    </section>
  </main>
)

const LinkProblem = ({ problem }: { problem: 'missing' | 'expired' }) =>
  problem === 'missing' ? (
    <GuidedEmpty
      title="This setup link is incomplete"
      why="Open the whole link the server printed when it started. It ends with a token."
    />
  ) : (
    <GuidedEmpty
      title="This setup link no longer works"
      why="A setup link works for a short time. Restart the server to get a new one, or sign in if setup is already finished."
      action={{ kind: 'link', href: './', label: 'Go to sign in', primary: true }}
    />
  )

const Heading = ({ id, moved, children }: { id: string; moved: boolean; children: ReactNode }) => (
  <h2 id={id} className="ghs-heading" tabIndex={-1} {...(moved ? { ref: focusNode } : {})}>
    {children}
  </h2>
)

const OwnerStep = ({ p }: { p: ReadyProps }) => {
  const problem = p.showErrors ? ownerProblem(p.draft) : undefined
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (ownerProblem(p.draft)) {
      const field = e.currentTarget.elements.namedItem('owner')
      if (field instanceof HTMLElement) field.focus()
    }
    p.onNext()
  }
  return (
    <form className="ghs-step" aria-labelledby="ghs-step-title" onSubmit={submit} noValidate>
      <div className="ghs-fields">
        {p.notice ? <Banner tone="danger">{p.notice}</Banner> : null}
        <Heading id="ghs-step-title" moved={p.moved}>
          Choose the owner
        </Heading>
        <p className="ghs-lead">
          People sign in with a GitHub App and see only what their own GitHub account can read. Choose who
          owns the app.
        </p>
        <Segmented
          label="Owner type"
          value={p.draft.ownerType}
          options={[
            { value: 'org', label: 'Organization' },
            { value: 'user', label: 'Personal account' },
          ]}
          onChange={p.onType}
        />
        {p.draft.ownerType === 'org' ? (
          <TextField
            label="Organization"
            value={p.draft.owner}
            onChange={p.onOwner}
            name="owner"
            mono
            autoCapitalize="none"
            hint="You must be an owner of the organization, or one of its app managers."
            error={problem}
          />
        ) : (
          <p className="ghs-lead">
            The app is created under the GitHub account you are signed in with in this browser. Sign in to the
            right account on GitHub first.
          </p>
        )}
      </div>
      <div className="ghs-actions">
        <Button type="submit" variant="primary" icon="arrow-right">
          Continue
        </Button>
      </div>
    </form>
  )
}

const facts = (info: SetupInfo, extra: KeyValueItem[] = []): KeyValueItem[] => [
  ...extra,
  ...(info.orgs.length
    ? [{ key: info.orgs.length > 1 ? 'Organizations' : 'Organization', value: info.orgs.join(', ') }]
    : []),
  ...(info.publicUrl ? [{ key: 'Server address', value: info.publicUrl }] : []),
  { key: 'App access', value: appAccess(info.permissions) },
]

const CreateStep = ({ p }: { p: ReadyProps }) => {
  const busy = p.handoff !== 'idle'
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!busy) p.onCreate()
  }
  return (
    <form className="ghs-step" aria-labelledby="ghs-step-title" onSubmit={submit}>
      <div className="ghs-fields">
        <Heading id="ghs-step-title" moved={p.moved}>
          Create the GitHub App
        </Heading>
        {p.createError ? (
          <ErrorState error={p.createError} onRetry={p.onCreate} />
        ) : (
          <>
            <p className="ghs-lead">
              Mitoshi sends GitHub a ready-made app request. You review and approve it there; nothing is
              pasted by hand, and the app key is never shown.
            </p>
            <KeyValueList
              items={facts(p.info, [
                p.draft.ownerType === 'org'
                  ? { key: 'Owner', value: p.draft.owner.trim(), hint: 'Organization' }
                  : {
                      key: 'Owner',
                      value: 'Your GitHub account',
                      hint: 'The account you are signed in with on GitHub',
                    },
              ])}
            />
          </>
        )}
      </div>
      <div className="ghs-actions">
        <Button icon="arrow-left" onClick={p.onBack} disabled={busy}>
          Back
        </Button>
        {p.createError ? null : (
          <Button
            type="submit"
            variant="primary"
            icon={busy ? 'refresh' : 'external'}
            className={busy ? 'is-spinning' : ''}
            disabled={busy}
          >
            {p.handoff === 'preparing'
              ? 'Preparing…'
              : p.handoff === 'opening'
                ? 'Opening GitHub…'
                : 'Create GitHub App'}
          </Button>
        )}
      </div>
      <span className="visually-hidden" role="status">
        {p.handoff === 'opening' ? 'Opening GitHub to approve the app.' : ''}
      </span>
    </form>
  )
}

const checkText = (note: CheckNote, state: SetupInfo['state']): string => {
  if (note === 'unreachable')
    return 'The server did not answer. It may still be restarting; check again in a moment.'
  if (note !== 'unchanged') return ''
  return state === 'done'
    ? 'The server has not restarted yet. Restart it, then check again.'
    : 'The app is not installed yet. Install it, then check again.'
}

const Finished = ({ p }: { p: ReadyProps }) => (
  <div className="ghs-step">
    <div className="ghs-fields">
      <Heading id="ghs-step-title" moved={p.moved}>
        Mitoshi is ready
      </Heading>
      <p className="ghs-lead">
        Sign in with GitHub. Each person sees only the repositories their own GitHub account can read.
      </p>
      <KeyValueList items={facts(p.info)} />
    </div>
    <div className="ghs-actions">
      <LinkButton href="./" variant="primary" icon="arrow-right">
        Sign in
      </LinkButton>
    </div>
  </div>
)

const Todo = ({ info }: { info: SetupInfo }) => (
  <ol className="ghs-todo">
    <li>
      <div className="ghs-todo-row">
        <span>
          Install the app on {info.orgs.length ? info.orgs.join(', ') : 'your organization'} so it can read
          its repositories.
        </span>
        {info.installUrl ? (
          <LinkButton href={info.installUrl} external icon="external">
            Install the app
          </LinkButton>
        ) : null}
      </div>
    </li>
    {info.restartRequired ? <li>Restart the server. It reads the new key when it starts.</li> : null}
  </ol>
)

const Waiting = ({ p }: { p: ReadyProps }) => {
  const installed = p.info.state === 'done'
  return (
    <div className="ghs-step">
      <div className="ghs-fields">
        <Heading id="ghs-step-title" moved={p.moved}>
          {installed ? 'The app is installed' : 'The GitHub App is created'}
        </Heading>
        {installed ? (
          <p className="ghs-lead">Restart the server to finish. It reads the new key when it starts.</p>
        ) : (
          <>
            <p className="ghs-lead">
              GitHub sent you back and the server stored the app key.{' '}
              {p.info.restartRequired ? 'Two things are left.' : 'One thing is left.'}
            </p>
            <Todo info={p.info} />
          </>
        )}
        <p className="ghs-note" role="status">
          {checkText(p.checkNote, p.info.state)}
        </p>
      </div>
      <div className="ghs-actions">
        <Button
          variant="primary"
          icon="refresh"
          className={p.checking ? 'is-spinning' : ''}
          disabled={p.checking}
          onClick={p.onCheck}
        >
          Check again
        </Button>
      </div>
    </div>
  )
}

const FinishStep = ({ p }: { p: ReadyProps }) => (isFinished(p.info) ? <Finished p={p} /> : <Waiting p={p} />)

const stageKey = ({ info, step }: ReadyProps): string =>
  info.state === 'needs_app' ? step : isFinished(info) ? 'ready' : info.state

const Ready = ({ p }: { p: ReadyProps }) => {
  const marks = stepMarks(p.info, p.step)
  return (
    <Frame marks={marks} foot={isFinished(p.info) ? '' : expiryNote(p.info.expiresAt)}>
      <div key={stageKey(p)} className="ghs-enter">
        {p.info.state !== 'needs_app' ? (
          <FinishStep p={p} />
        ) : p.step === 'owner' ? (
          <OwnerStep p={p} />
        ) : (
          <CreateStep p={p} />
        )}
      </div>
    </Frame>
  )
}

/** The first-run setup card for every state of the page: the owner step, the create step, the way back from GitHub, and the states of a bad link, a wait and a failed call. */
export const SetupView = (props: SetupViewProps) => {
  switch (props.kind) {
    case 'loading':
      return (
        <Frame marks={null}>
          <Skeleton lines={5} />
        </Frame>
      )
    case 'link':
      return (
        <Frame marks={null}>
          <LinkProblem problem={props.problem} />
        </Frame>
      )
    case 'failed':
      return (
        <Frame marks={null}>
          <ErrorState error={props.error} onRetry={props.onRetry} />
        </Frame>
      )
    default:
      return <Ready p={props} />
  }
}
