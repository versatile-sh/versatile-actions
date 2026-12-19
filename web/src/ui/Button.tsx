import type { ButtonHTMLAttributes, HTMLAttributes, ReactNode } from 'react'
import { safeHref } from '../lib/safeHref'
import { Icon, type IconName } from './Icon'
import { RouteLink } from './RouteLink'

export type ButtonVariant = 'primary' | 'secondary' | 'ghost'

type ButtonBase = Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'> & {
  variant?: ButtonVariant
  icon?: IconName
}

/** A button with a visible label, or an icon-only one that must carry an accessible name. */
export type ButtonProps = ButtonBase &
  (
    | { children: ReactNode }
    | { children?: undefined; 'aria-label': string }
    | { children?: undefined; 'aria-labelledby': string }
  )

export const Button = ({
  variant = 'secondary',
  icon,
  children,
  className,
  type = 'button',
  ...rest
}: ButtonProps) => (
  <button
    type={type}
    className={['btn', `btn-${variant}`, children ? '' : 'btn-icon', className ?? '']
      .filter(Boolean)
      .join(' ')}
    {...rest}
  >
    {icon ? <Icon name={icon} /> : null}
    {children ? <span className="btn-label">{children}</span> : null}
  </button>
)

export type LinkButtonProps = Omit<HTMLAttributes<HTMLElement>, 'children'> & {
  href: string
  icon?: IconName
  children?: ReactNode
  external?: boolean
  label?: string
  variant?: ButtonVariant
  onNavigate?: () => void
  download?: boolean | string
}

const isRoute = (href: string, external: boolean | undefined): boolean => !external && href.startsWith('#')

/** A button that navigates (ghost unless `variant` says otherwise): a router button for `#/` targets, a real link for external and server addresses. */
export const LinkButton = ({
  href,
  icon,
  children,
  external,
  label,
  variant = 'ghost',
  download,
  onNavigate,
  ...rest
}: LinkButtonProps) => {
  const className = ['btn', `btn-${variant}`, children ? '' : 'btn-icon'].filter(Boolean).join(' ')
  const body = (
    <>
      {icon ? <Icon name={icon} /> : null}
      {children ? <span className="btn-label">{children}</span> : null}
    </>
  )
  if (isRoute(href, external))
    return (
      <RouteLink
        to={href}
        className={className}
        {...(onNavigate ? { onNavigate } : {})}
        {...(label ? { 'aria-label': label } : {})}
        {...rest}
      >
        {body}
      </RouteLink>
    )
  return (
    <a
      className={className}
      href={external ? safeHref(href) : href}
      aria-label={label}
      {...(download === undefined ? {} : { download })}
      {...rest}
      {...(external ? { target: '_blank', rel: 'noreferrer noopener' } : {})}
    >
      {body}
    </a>
  )
}
