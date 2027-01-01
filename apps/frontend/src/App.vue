<script setup lang="ts">
// Root component: asks for the access token, then renders the router view.
import AccessTokenPrompt from '@/components/connect/AccessTokenPrompt.vue'
import { accessToken } from '@/services/accessToken'
</script>

<template>
  <RouterView v-if="accessToken" />
  <AccessTokenPrompt v-else />
</template>
