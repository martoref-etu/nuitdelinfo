<script setup lang="ts">
import { onMounted, ref } from 'vue'

const message = ref<string>('Chargement…')
const error = ref<string | null>(null)

onMounted(async () => {
  try {
    const res = await fetch('/api/status')
    if (!res.ok) throw new Error(`HTTP ${res.status}`)
    const data: { message: string } = await res.json()
    message.value = data.message
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
})
</script>

<template>
  <main>
    <h1>Nuit de l'Info</h1>
    <p v-if="error" class="error">Erreur API : {{ error }}</p>
    <p v-else>
      Réponse de l'API : <strong>{{ message }}</strong>
    </p>
  </main>
</template>

<style scoped>
main {
  font-family: system-ui, sans-serif;
  max-width: 40rem;
  margin: 4rem auto;
  padding: 0 1rem;
}
.error {
  color: #c0392b;
}
</style>
