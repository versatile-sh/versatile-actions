import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Avatar } from './Avatar'
import { LinkButton } from './Button'
import { Card } from './Card'
import { Chip } from './Chip'
import { ClipLink } from './ClipLink'
import { CopyButton } from './CopyButton'
import { TextField } from './Field'
import { ListOption } from './ListOption'
import { Menu, MenuItem } from './Menu'
import { SearchField } from './SearchField'
import { SearchTrigger } from './SearchTrigger'
import { Empty } from './Skeleton'
import { StatGrid } from './StatGrid'
import { Table, Td } from './Table'

const html = (node: React.ReactNode): string => renderToStaticMarkup(node)

describe('search chrome', () => {
  it('draws a field and a trigger with the same class and the size as data', () => {
    const field = html(<SearchField label="Find" placeholder="Find" value="" onChange={() => {}} size="lg" />)
    const trigger = html(<SearchTrigger label="Find" placeholder="Find…" size="lg" />)
    expect(field).toContain('class="search-field"')
    expect(field).toContain('data-size="lg"')
    expect(trigger).toContain('search-field search-trigger')
    expect(trigger).toContain('data-size="lg"')
  })

  it('puts the trailing slot after the control and names the trigger by its label', () => {
    const field = html(
      <SearchField label="Find" placeholder="Find" value="" onChange={() => {}} trailing={<kbd>Esc</kbd>} />,
    )
    expect(field.indexOf('<input')).toBeLessThan(field.indexOf('<kbd>Esc</kbd>'))
    expect(field).toContain('aria-label="Find"')
    expect(field.startsWith('<div')).toBe(true)
    expect(
      html(<SearchField label="Find" placeholder="Find" value="" onChange={() => {}} />).startsWith('<label'),
    ).toBe(true)
    const trigger = html(<SearchTrigger label="Search or jump to" placeholder="Search or jump to…" />)
    expect(trigger).toContain('aria-label="Search or jump to"')
    expect(trigger).toContain('type="button"')
  })
})

describe('Menu', () => {
  it('renders a menu of items that are buttons, router links or new-tab links', () => {
    const out = html(
      <Menu label="Tools">
        <MenuItem icon="sun" onSelect={() => {}}>
          Theme
        </MenuItem>
        <MenuItem icon="sliders" to="#/settings" active>
          Settings
        </MenuItem>
        <MenuItem icon="book" href="https://example.com">
          Docs
        </MenuItem>
      </Menu>,
    )
    expect(out).toContain('role="menu"')
    expect(out.match(/role="menuitem"/g)).toHaveLength(3)
    expect(out).toContain('aria-current="page"')
    expect(out).toContain('target="_blank"')
    expect(out).toContain('rel="noreferrer noopener"')
  })
})

describe('ListOption', () => {
  it('is pressed only when it is a toggle, and shows the check when selected', () => {
    expect(html(<ListOption>Plain</ListOption>)).not.toContain('aria-pressed')
    const on = html(<ListOption selected>Last hour</ListOption>)
    expect(on).toContain('aria-pressed="true"')
    expect(on).toContain('is-selected')
    expect(html(<ListOption selected={false}>Last day</ListOption>)).toContain('aria-pressed="false"')
  })

  it('adds a second line for the detail', () => {
    expect(html(<ListOption detail="2 filters">Name</ListOption>)).toContain('list-option-detail')
  })
})

describe('Chip', () => {
  it('stays a plain reference without onRemove and gains a named remove button with it', () => {
    expect(html(<Chip>main</Chip>)).not.toContain('button')
    const out = html(
      <Chip onRemove={() => {}} removeLabel="Remove status:failed">
        status:failed
      </Chip>,
    )
    expect(out).toContain('aria-label="Remove status:failed"')
    expect(out).toContain('is-removable')
  })
})

describe('Empty', () => {
  it('has a block and a one-line inline size', () => {
    expect(html(<Empty title="Nothing here" />)).toContain('class="empty"')
    const inline = html(<Empty size="inline" title="No saved view yet." />)
    expect(inline).toContain('class="empty-inline"')
    expect(inline).not.toContain('empty-title')
  })
})

describe('CopyButton', () => {
  it('names what it copies and announces through a polite status', () => {
    const out = html(<CopyButton text="abc" subject="the run link" />)
    expect(out).toContain('aria-label="Copy the run link"')
    expect(out).toContain('aria-live="polite"')
    expect(out).toContain('Copy')
  })

  it('is icon only with a null label', () => {
    const out = html(<CopyButton text="abc" subject="the id" label={null} />)
    expect(out).toContain('btn-icon')
    expect(out).not.toContain('btn-label')
  })
})

describe('TextField', () => {
  it('takes a datetime-local type and the mono face', () => {
    const out = html(<TextField label="From" type="datetime-local" mono value="" onChange={() => {}} />)
    expect(out).toContain('type="datetime-local"')
    expect(out).toContain('field-input mono')
  })

  it('links the error as the control note', () => {
    const out = html(<TextField label="To" value="" onChange={() => {}} error="Too early" />)
    expect(out).toContain('aria-invalid="true"')
    expect(out).toContain('role="alert"')
  })
})

describe('Avatar', () => {
  it('draws a glyph for an icon and initials for a name', () => {
    expect(html(<Avatar icon="repo" />)).toContain('<svg')
    expect(html(<Avatar icon="repo" />)).not.toContain('avatar-initials')
    expect(html(<Avatar name="acme" />)).toContain('avatar-initials')
  })
})

describe('Card and StatGrid', () => {
  it('renders a button card that acts and a link card that navigates', () => {
    const button = html(
      <Card as="button" onClick={() => {}} aria-haspopup="dialog">
        Body
      </Card>,
    )
    expect(button).toContain('<button')
    expect(button).toContain('is-action')
    const link = html(
      <Card as="link" to="#/repos">
        Body
      </Card>,
    )
    expect(link).toContain('href="#/repos"')
  })

  it('wraps tiles in the auto grid', () => {
    expect(html(<StatGrid>x</StatGrid>)).toContain('stat-tiles')
  })
})

describe('Td', () => {
  it('names its column for the stacked card when given a label', () => {
    expect(html(<Td label="Started">1h</Td>)).toContain('data-label="Started"')
  })
  it('adds no label attribute without one', () => {
    expect(html(<Td>1h</Td>)).not.toContain('data-label')
  })
})

describe('ClipLink', () => {
  const link = html(
    <ClipLink to="#/r/o/a" tip="o/a: a very long title that the column cuts">
      A very long title
    </ClipLink>,
  )
  it('is one anchor with the clip class and the route', () => {
    expect(link).toContain('class="route-link clip"')
    expect(link).toContain('href="#/r/o/a"')
    expect(link.match(/<a /g)).toHaveLength(1)
  })
  it('keeps its own class beside clip and never uses the native title', () => {
    const named = html(
      <ClipLink to="#/x" tip="Full" className="hm-name">
        Short
      </ClipLink>,
    )
    expect(named).toContain('class="route-link clip hm-name"')
    expect(named).not.toContain('title="')
  })
  it('describes the link with the full text for assistive technology', () => {
    expect(link).toContain('aria-describedby=')
    expect(link).toContain('o/a: a very long title that the column cuts')
  })
})

const wrap = (sticky: boolean | 'wide'): string =>
  html(
    <Table sticky={sticky}>
      <tbody />
    </Table>,
  ).split('>')[0] ?? ''

describe('Table sticky', () => {
  it('pins the head and lets the table overflow with a plain sticky', () => {
    expect(wrap(true)).toContain('dt-wrap is-sticky')
    expect(wrap(true)).not.toContain('is-sticky-wide')
  })

  it('marks the wrapper of a wide sticky table so it scrolls sideways on a narrow page', () => {
    expect(wrap('wide')).toContain('dt-wrap is-sticky is-sticky-wide')
  })

  it('draws no sticky class without sticky', () => {
    expect(wrap(false)).not.toContain('is-sticky')
  })
})

describe('LinkButton', () => {
  it('is a ghost button unless a variant says otherwise', () => {
    expect(html(<LinkButton href="/auth/link">Link</LinkButton>)).toContain('class="btn btn-ghost"')
  })

  it('takes the primary variant of the button scale', () => {
    expect(
      html(
        <LinkButton href="/auth/link" variant="primary">
          Link
        </LinkButton>,
      ),
    ).toContain('class="btn btn-primary"')
  })
})
