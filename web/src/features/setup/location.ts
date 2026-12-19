import { href, parseRoute } from '../../app/route'

type Where = { pathname: string; search: string; hash: string }

/** The address of the app's own setup route for a setup link the server opened as a path (`/setup?token=`), or null for any other address. */
export const setupLocation = ({ pathname, search, hash }: Where): string | null => {
  const base = /^(.*\/)setup\/?$/.exec(pathname)?.[1]
  if (base === undefined) return null
  const query = new URLSearchParams(search)
  const fromHash = parseRoute(hash)
  const known = fromHash.name === 'setup' ? fromHash : null
  const token = query.get('token') ?? known?.token
  const error = query.get('error') ?? known?.error
  query.delete('token')
  query.delete('error')
  const rest = query.toString()
  return `${base}${rest ? `?${rest}` : ''}${href({ name: 'setup', ...(token ? { token } : {}), ...(error ? { error } : {}) })}`
}
