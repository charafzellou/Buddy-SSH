<script setup lang="ts">
import { ref } from 'vue'
import { setAccessToken } from '@/services/accessToken'

const value = ref('')
const invalid = ref(false)

function submit(): void {
  invalid.value = !setAccessToken(value.value)
}
</script>

<template>
  <main class="flex min-h-screen items-center justify-center px-4">
    <form class="w-full max-w-md space-y-4" @submit.prevent="submit">
      <h1 class="text-2xl font-semibold">Buddy-SSH</h1>
      <label class="block space-y-2">
        <span class="text-sm font-medium">Access token</span>
        <input
          v-model="value"
          type="password"
          autocomplete="off"
          class="w-full rounded-2xl border border-slate-300 bg-transparent px-4 py-3 text-sm outline-none focus:border-sky-500 dark:border-slate-700"
        />
      </label>
      <p v-if="invalid" role="alert" class="text-sm text-rose-600 dark:text-rose-400">
        Enter the server's BUDDY_SSH_TOKEN. It cannot contain spaces, commas, slashes or "=".
      </p>
      <button type="submit" class="rounded-full bg-sky-500 px-5 py-2 text-sm font-medium text-white hover:bg-sky-400">
        Continue
      </button>
    </form>
  </main>
</template>
