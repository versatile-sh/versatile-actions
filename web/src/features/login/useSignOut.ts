import { href } from '../../app/route'
import { useLogoutMutation } from './api'

/** Ends the session on the server, then opens the sign-in page on a fresh load so the app reads the session again. */
export const useSignOut = (): (() => void) => {
  const [logout] = useLogoutMutation()
  return () => {
    void logout().finally(() => {
      location.replace(href({ name: 'login' }))
      location.reload()
    })
  }
}
