// @vitest-environment jsdom

import { describe, expect, it } from 'vitest'
import { createApp, nextTick } from 'vue'
import App from './App.vue'
import { accessToken, forgetAccessToken } from './services/accessToken'

describe('App access token', () => {
  it('asks for the token before showing the app and keeps it for the tab', async () => {
    const root = document.createElement('div')
    const app = createApp(App)
    app.component('RouterView', { template: '<div>workspace</div>' })
    app.mount(root)
    expect(root.textContent).not.toContain('workspace')

    const input = root.querySelector('input') as HTMLInputElement
    const submit = async (value: string): Promise<void> => {
      input.value = value
      input.dispatchEvent(new Event('input'))
      ;(root.querySelector('form') as HTMLFormElement).dispatchEvent(new Event('submit'))
      await nextTick()
    }

    await submit('has space')
    expect(root.querySelector('[role="alert"]')).not.toBeNull()
    expect(accessToken.value).toBe('')

    await submit(' 0123abcd ')
    expect(root.textContent).toContain('workspace')
    expect(sessionStorage.getItem('buddy-ssh.access-token')).toBe('0123abcd')

    forgetAccessToken()
    await nextTick()
    expect(sessionStorage.getItem('buddy-ssh.access-token')).toBeNull()
    expect(root.querySelector('input')).not.toBeNull()

    app.unmount()
  })
})
