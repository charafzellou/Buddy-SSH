// TEMPORARY (pre-M6): the known-hosts store needs an AES-256-GCM key to
// encrypt fingerprints at rest, but the real key (an HKDF subkey derived from
// the user's master password) does not exist until M6 lands
// (crypto/keys.ts deriveSubkey).
//
// Interim: a random, non-extractable key generated once per browser profile
// and kept in IndexedDB next to the records, so pins survive a page reload.
// The encryption therefore does not protect against code running on this
// origin, which can use the stored key.
//
// TODO(M6): replace getInterimKnownHostsKey() with
// deriveSubkey(useAuthStore().derivedKey, 'known-hosts') once useAuthStore
// and crypto/keys.ts exist, and migrate any interim-encrypted records.

import { getOrAddMeta } from '@/services/storage'

export const interimKnownHostsKeyId = 'interim-browser-key'

let cachedKey: Promise<CryptoKey> | null = null

export function getInterimKnownHostsKey(): Promise<CryptoKey> {
  if (!cachedKey) {
    cachedKey = crypto.subtle
      .generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt'])
      .then((key) => getOrAddMeta('known-hosts-key', key))
  }

  return cachedKey
}

// resetInterimKnownHostsKeyForTests drops the in-memory copy, as a page reload
// would.
export function resetInterimKnownHostsKeyForTests(): void {
  cachedKey = null
}
