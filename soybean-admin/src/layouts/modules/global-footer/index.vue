<script setup lang="ts">
defineOptions({
  name: 'GlobalFooter'
});

const sourceUrl = import.meta.env.VITE_SOURCE_URL || 'https://github.com/lollinoo/rustdesk-api-server-pro-internal';
</script>

<template>
  <DarkModeContainer class="h-full flex-center">
    <a :href="sourceUrl" target="_blank" rel="noopener noreferrer">Source code · AGPLv3</a>
  </DarkModeContainer>
</template>
