<script setup lang="ts">
import { computed } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import AppShell from '@/layouts/AppShell.vue'

const route = useRoute()
const isBlankLayout = computed(() => route.meta.layout === 'blank')
</script>

<template>
  <RouterView v-if="isBlankLayout" />
  <AppShell v-else>
    <RouterView />
  </AppShell>
</template>
