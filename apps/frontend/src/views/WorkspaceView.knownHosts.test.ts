// @vitest-environment jsdom

import 'fake-indexeddb/auto'

import { VueQueryPlugin } from '@tanstack/vue-query'
import { createPinia, setActivePinia } from 'pinia'
import { describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, nextTick } from 'vue'
import { resetInterimKnownHostsKeyForTests } from '@/crypto/interimKnownHostsKey'
import { closeDatabaseForTests, getKnownHost, putKnownHost } from '@/services/storage'
import { useKnownHostsStore } from '@/stores/useKnownHostsStore'
import { useSessionStore } from '@/stores/useSessionStore'
import WorkspaceView from './WorkspaceView.vue'

const transports = vi.hoisted(
  () => [] as { onError?: (error: unknown) => void; send: ReturnType<typeof vi.fn> }[],
)

vi.mock('@/services/transport', () => ({
  WebSocketTransport: class {
    onError?: (error: unknown) => void
    close = vi.fn()
    connect = vi.fn().mockResolvedValue(undefined)
    send = vi.fn()
    constructor() {
      transports.push(this)
    }
  },
}))

vi.mock('@/components/connect/QuickConnectDialog.vue', () => ({
  default: defineComponent({
    emits: ['connect'],
    setup(_, { emit }) {
      const store = useSessionStore()
      function connect(): void {
        const tab = store.openTab({ label: 'ops@example.com', state: 'connecting' })
        emit('connect', {
          tabId: tab.id,
          username: 'ops',
          host: 'example.com',
          port: 22,
          authMethod: 'password',
          password: 'unused',
        })
      }
      return { connect }
    },
    template: `<button data-testid="confirm-connect" @click="connect">Connect</button>`,
  }),
}))

vi.mock('@/components/terminal/TerminalPane.vue', () => ({
  default: defineComponent({ template: '<div />' }),
}))

describe('known host after a page reload', () => {
  it('sends the pin and warns when the server presents a different key', async () => {
    setActivePinia(createPinia())
    await useKnownHostsStore().pin('example.com:22', 'ssh-ed25519', 'SHA256:original')

    // A reload drops every in-memory value; only IndexedDB survives.
    resetInterimKnownHostsKeyForTests()
    await closeDatabaseForTests()

    const root = document.createElement('div')
    const app = createApp(WorkspaceView)
    app.use(createPinia())
    app.use(VueQueryPlugin)
    app.mount(root)
    ;(root.querySelector('[data-testid="confirm-connect"]') as HTMLButtonElement).click()

    await vi.waitFor(() => expect(transports[0]?.send).toHaveBeenCalled())
    expect(transports[0]?.send.mock.calls[0]?.[0].payload.hostKey).toEqual({
      mode: 'pinned',
      fingerprint: 'SHA256:original',
      algorithm: 'ssh-ed25519',
    })

    transports[0]?.onError?.({
      v: 1,
      type: 'ERROR',
      payload: {
        code: 'HOST_KEY_MISMATCH',
        message: 'host key mismatch for example.com:22: got SHA256:rotated want SHA256:original',
      },
    })
    await vi.waitFor(() => expect(root.textContent).toContain('Host Key Changed'))
    await nextTick()
    expect(root.textContent).toContain('SHA256:rotated')

    app.unmount()
  })

  it('treats a record written with the former per-page key as unknown', async () => {
    setActivePinia(createPinia())
    const store = useKnownHostsStore()
    await store.pin('old.example.com:22', 'ssh-ed25519', 'SHA256:old')
    const record = await getKnownHost('old.example.com:22')
    if (!record) {
      throw new Error('expected a record')
    }
    await putKnownHost({ ...record, meta: { ...record.meta, keyId: 'interim-session-key' } })

    expect(await store.lookup('old.example.com:22')).toBeNull()
  })
})
