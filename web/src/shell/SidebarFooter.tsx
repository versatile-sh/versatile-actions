import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, useRoute } from '../app/route'
import { setHelp, toggleTheme } from '../app/uiSlice'
import { openHelp } from '../features/help/helpStore'
import { useSignOut } from '../features/login/useSignOut'
import { useOverview } from '../features/overview/api'
import { useNow } from '../lib/now'
import { Avatar, Button, Collapse, Icon, Kbd, LinkButton, Menu, MenuItem, Popover } from '../ui'
import { OrgSwitcher } from './OrgSwitcher'
import { sessionOf } from './session'

const showDocs = () => openHelp({ view: 'guide' })

const Updated = ({ at }: { at: number | undefined }) => {
  const now = useNow()
  if (at === undefined) return <span className="side-meta muted">not updated yet</span>
  const s = Math.max(0, Math.round((now - at) / 1000))
  return <span className="side-meta muted">updated {s < 60 ? `${s}s` : `${Math.floor(s / 60)}m`} ago</span>
}

type Actions = {
  dark: boolean
  onSettings: boolean
  toggleTheme: () => void
  showHelp: () => void
  signOut: (() => void) | null
}

const SETTINGS = href({ name: 'settings' })

const Tools = ({ a, expanded }: { a: Actions; expanded: boolean }) => {
  const signOut = a.signOut
  return (
    <div className="side-tools">
      <Button
        variant="ghost"
        icon={a.dark ? 'sun' : 'moon'}
        aria-label={a.dark ? 'Switch to light theme' : 'Switch to dark theme'}
        onClick={a.toggleTheme}
      />
      <Button variant="ghost" icon="keyboard" aria-label="Keyboard shortcuts" onClick={a.showHelp} />
      <Button
        variant="ghost"
        icon="book"
        aria-label="Documentation"
        aria-haspopup="dialog"
        onClick={showDocs}
      />
      <LinkButton
        href={SETTINGS}
        icon="sliders"
        label="Settings"
        {...(a.onSettings ? { 'aria-current': 'page' as const } : {})}
      />
      <OrgSwitcher expanded={expanded} />
      {signOut ? <Button variant="ghost" icon="logout" aria-label="Sign out" onClick={signOut} /> : null}
    </div>
  )
}

const RailMenu = ({ a }: { a: Actions }) => (
  <Popover
    label="Menu"
    placement="right-end"
    caret={false}
    triggerClassName="side-menu-btn"
    trigger={<Icon name="more" />}
  >
    {(close) => (
      <Menu label="Menu">
        <MenuItem
          icon={a.dark ? 'sun' : 'moon'}
          onSelect={() => {
            close()
            a.toggleTheme()
          }}
        >
          {a.dark ? 'Light theme' : 'Dark theme'}
        </MenuItem>
        <MenuItem
          icon="keyboard"
          trailing={<Kbd>?</Kbd>}
          onSelect={() => {
            close()
            a.showHelp()
          }}
        >
          Keyboard shortcuts
        </MenuItem>
        <MenuItem
          icon="book"
          onSelect={() => {
            close()
            showDocs()
          }}
        >
          Documentation
        </MenuItem>
        <MenuItem icon="sliders" to={SETTINGS} active={a.onSettings} onSelect={close}>
          Settings
        </MenuItem>
        {a.signOut ? (
          <MenuItem
            icon="logout"
            onSelect={() => {
              close()
              a.signOut?.()
            }}
          >
            Sign out
          </MenuItem>
        ) : null}
      </Menu>
    )}
  </Popover>
)

/** The account and the tools at the foot of the sidebar; the full row and the rail menu are both mounted, one open at a time. */
type FooterProps = { expanded: boolean }

export const SidebarFooter = ({ expanded }: FooterProps) => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const theme = useAppSelector((s) => s.ui.theme)
  const route = useRoute()
  const { fulfilledTimeStamp } = useOverview()
  const signOut = useSignOut()
  const session = sessionOf(config)
  const demo = session.mode === 'demo'
  const actions: Actions = {
    dark: theme === 'dark',
    onSettings: route.name === 'settings',
    toggleTheme: () => dispatch(toggleTheme()),
    showHelp: () => dispatch(setHelp(true)),
    signOut: session.mode === 'team' && session.signedIn ? signOut : null,
  }

  return (
    <footer className="side-foot">
      <div className="side-user">
        <Avatar name={session.name} github={session.signedIn} />
        <div className="side-user-text" aria-hidden={!expanded}>
          <span className="side-user-name">{session.name}</span>
          <span className="side-user-sub">
            {demo ? (
              <span className="side-meta side-demo">Demo data</span>
            ) : (
              <>
                <span className="side-mode">{session.mode}</span>
                <span className="side-dot" aria-hidden>
                  ·
                </span>
                <Updated at={fulfilledTimeStamp} />
              </>
            )}
          </span>
        </div>
      </div>
      <Collapse open={expanded}>
        <div className="side-more-tools">
          <Tools a={actions} expanded={expanded} />
          {config.version ? <span className="side-version mono muted">v{config.version}</span> : null}
        </div>
      </Collapse>
      <Collapse open={!expanded}>
        <div className="side-rail-row">
          <RailMenu a={actions} />
          <OrgSwitcher expanded={expanded} />
        </div>
      </Collapse>
    </footer>
  )
}
