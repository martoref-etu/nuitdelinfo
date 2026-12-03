import { onUnmounted, watch, type Ref } from 'vue'
import type { Alert } from '@/api/types'
import { useVoicePref } from '@/composables/usePrefs'

const VIBRATION: Record<string, number[]> = {
  critical: [300, 120, 300, 120, 300],
  warning: [250],
  info: [],
}

let frenchVoice: SpeechSynthesisVoice | null | undefined

function pickVoice(): SpeechSynthesisVoice | null {
  if (frenchVoice !== undefined) return frenchVoice
  const voices = window.speechSynthesis.getVoices()
  if (voices.length === 0) return null
  frenchVoice = voices.find((v) => v.lang.toLowerCase().startsWith('fr')) ?? null
  return frenchVoice
}

/**
 * Les mains sont prises, les yeux sur le terrain : chaque nouvelle alerte est
 * lue à voix haute en français et fait vibrer le téléphone selon sa gravité.
 * Les alertes déjà présentes à l'ouverture ne sont pas relues.
 */
export function useAlertVoice(alerts: Ref<Alert[] | undefined>) {
  const { flag: voiceOn } = useVoicePref()
  let known: Set<string> | null = null
  const canSpeak = typeof window !== 'undefined' && 'speechSynthesis' in window

  function announce(a: Alert): void {
    const pattern = VIBRATION[a.severity] ?? []
    if (pattern.length) navigator.vibrate?.(pattern)
    if (!canSpeak || !voiceOn.value) return
    const u = new SpeechSynthesisUtterance(`${a.title}. ${a.message}`)
    u.lang = 'fr-FR'
    const v = pickVoice()
    if (v) u.voice = v
    u.rate = 1.05
    // Une alerte critique passe devant ce qui est en train d'être lu.
    if (a.severity === 'critical') window.speechSynthesis.cancel()
    window.speechSynthesis.speak(u)
  }

  watch(alerts, (list) => {
    if (!list) return
    const ids = new Set(list.map((a) => a.id))
    if (known) {
      for (const a of list) if (!known.has(a.id)) announce(a)
    }
    // On ne garde que les identifiants encore ouverts : l'ensemble reste borné.
    known = ids
  })

  function test(): void {
    announce({
      id: 'test',
      type: 'test',
      severity: 'info',
      title: 'Essai de la voix',
      message: 'Les alertes seront lues ainsi.',
      createdAt: new Date().toISOString(),
    })
  }

  onUnmounted(() => {
    if (canSpeak) window.speechSynthesis.cancel()
  })

  return { canSpeak, test }
}
