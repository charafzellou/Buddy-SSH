import { ref } from 'vue'

// The backend's shared token is typed in at run time and kept for this browser
// tab only. It is never part of the build.
const storageKey = 'buddy-ssh.access-token'

// The token travels in a WebSocket subprotocol name, which only allows HTTP
// token characters.
const validToken = /^[!#$%&'*+\-.^_`|~0-9A-Za-z]+$/

export const accessToken = ref(sessionStorage.getItem(storageKey) ?? '')

export function setAccessToken(value: string): boolean {
  const token = value.trim()
  if (!validToken.test(token)) {
    return false
  }

  sessionStorage.setItem(storageKey, token)
  accessToken.value = token
  return true
}

export function forgetAccessToken(): void {
  sessionStorage.removeItem(storageKey)
  accessToken.value = ''
}
