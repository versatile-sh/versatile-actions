import { describe, expect, it } from 'vite-plus/test'
import { setupLocation } from './location'

const at = (pathname: string, search = '', hash = '') => setupLocation({ pathname, search, hash })

describe('setupLocation', () => {
  it('moves the token of the path the server redirects to into the setup route', () => {
    expect(at('/setup', '?token=abc')).toBe('/#/setup?token=abc')
  })

  it('keeps the folder the app is served from', () => {
    expect(at('/mitoshi/setup', '?token=abc')).toBe('/mitoshi/#/setup?token=abc')
  })

  it('accepts a trailing slash', () => {
    expect(at('/setup/', '?token=abc')).toBe('/#/setup?token=abc')
  })

  it('carries the error code of a failed return', () => {
    expect(at('/setup', '?token=abc&error=exchange_failed')).toBe('/#/setup?token=abc&error=exchange_failed')
  })

  it('keeps the other query parameters where they are', () => {
    expect(at('/setup', '?token=abc&demo')).toBe('/?demo=#/setup?token=abc')
  })

  it('reads a token a person pasted after the hash when the path has none', () => {
    expect(at('/setup', '', '#/setup?token=abc')).toBe('/#/setup?token=abc')
  })

  it('opens the incomplete link page when the path has no token', () => {
    expect(at('/setup')).toBe('/#/setup')
  })

  it('keeps a token that needs escaping intact', () => {
    expect(at('/setup', '?token=a%2Bb%3D%3D')).toBe('/#/setup?token=a%2Bb%3D%3D')
  })

  it.each(['/', '/settings', '/setup/other', '/a/setup/x', '/mysetup'])('leaves %s alone', (path) => {
    expect(at(path, '?token=abc')).toBeNull()
  })
})
