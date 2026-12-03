import { onUnmounted, shallowRef, watch, type Ref } from 'vue'
import { enc } from '@/api/client'
import { useOutbox } from '@/composables/useOutbox'

interface BatteryManagerLike {
  level: number
  charging: boolean
}

interface NavigatorBattery extends Navigator {
  getBattery?: () => Promise<BatteryManagerLike>
}

interface MotionCtor {
  requestPermission?: () => Promise<'granted' | 'denied'>
}

const SEND_MS = 30_000
// Chute : une phase de quasi-apesanteur suivie d'un choc, en moins d'une seconde.
const FREE_FALL = 3 // m/s²
const IMPACT = 25 // m/s²

/**
 * Le téléphone de l'explorateur rend compte au QG : position, batterie,
 * activité, chute. Les envois passent par la boîte d'envoi hors ligne.
 *
 * Le minuteur n'est volontairement pas suspendu quand l'onglet est caché :
 * c'est le fil de vie de l'explorateur (le navigateur le ralentit de lui-même).
 */
export function useTelemetrySender(explorerId: Ref<string | null>, enabled: Ref<boolean>) {
  const { send } = useOutbox()
  const lastSentAt = shallowRef<number | null>(null)
  const gpsError = shallowRef<string | null>(null)
  const fallDetected = shallowRef<number | null>(null)

  let watchId: number | null = null
  let timer: number | null = null
  let initialTimer: number | null = null
  let runId = 0
  let position: GeolocationPosition | null = null
  let previous: GeolocationPosition | null = null
  let battery: BatteryManagerLike | null = null
  let freeFallAt = 0

  function activity(): string | undefined {
    const speed = position?.coords.speed
    if (typeof speed === 'number' && !Number.isNaN(speed)) {
      return speed < 0.3 ? 'immobile' : speed < 2.5 ? 'marche' : 'course'
    }
    if (position && previous) {
      const dt = (position.timestamp - previous.timestamp) / 1000
      if (dt > 0) {
        const dLat = (position.coords.latitude - previous.coords.latitude) * 111_320
        const dLon =
          (position.coords.longitude - previous.coords.longitude) *
          111_320 *
          Math.cos((position.coords.latitude * Math.PI) / 180)
        const v = Math.hypot(dLat, dLon) / dt
        return v < 0.3 ? 'immobile' : v < 2.5 ? 'marche' : 'course'
      }
    }
    return undefined
  }

  async function report(fall = false): Promise<void> {
    const id = explorerId.value
    if (!id) return
    const body: Record<string, unknown> = {}
    if (position) {
      body.lat = position.coords.latitude
      body.lon = position.coords.longitude
      body.accuracy = Math.round(position.coords.accuracy)
      if (position.coords.altitude !== null) body.altitude = position.coords.altitude
    }
    if (battery) {
      body.battery = Math.round(battery.level * 100)
      body.charging = battery.charging
    }
    const act = activity()
    if (act) body.activity = fall ? 'immobile' : act
    if (fall) body.fall = true
    if (Object.keys(body).length === 0) return
    try {
      await send('telemetry', 'POST', `/api/explorers/${enc(id)}/telemetry`, body)
      lastSentAt.value = Date.now()
    } catch {
      // Refus de l'API (valeur hors bornes) : le prochain envoi réessaiera.
    }
  }

  function onMotion(e: DeviceMotionEvent): void {
    const a = e.accelerationIncludingGravity
    if (!a || a.x === null || a.y === null || a.z === null) return
    const g = Math.hypot(a.x, a.y, a.z)
    const now = performance.now()
    if (g < FREE_FALL) freeFallAt = now
    else if (g > IMPACT && now - freeFallAt < 1000) {
      freeFallAt = 0
      fallDetected.value = Date.now()
      navigator.vibrate?.([400, 150, 400])
      void report(true)
    }
  }

  async function start(): Promise<void> {
    stop()
    const myRun = runId
    if ('geolocation' in navigator) {
      watchId = navigator.geolocation.watchPosition(
        (p) => {
          previous = position
          position = p
          gpsError.value = null
        },
        (err) => {
          gpsError.value = err.code === err.PERMISSION_DENIED ? 'GPS refusé' : 'GPS indisponible'
        },
        { enableHighAccuracy: true, maximumAge: 15_000, timeout: 30_000 },
      )
    } else {
      gpsError.value = 'Pas de GPS sur cet appareil'
    }
    try {
      const b = (await (navigator as NavigatorBattery).getBattery?.()) ?? null
      if (myRun !== runId) return
      battery = b
    } catch {
      if (myRun !== runId) return
      battery = null
    }
    // iOS : la permission des capteurs se demande sur un geste (le bouton qui active le partage).
    const motion = window.DeviceMotionEvent as unknown as MotionCtor | undefined
    try {
      if (typeof motion?.requestPermission === 'function') await motion.requestPermission()
    } catch {
      // Pas de détection de chute, le reste fonctionne.
    }
    if (myRun !== runId) return
    window.addEventListener('devicemotion', onMotion)
    timer = window.setInterval(() => void report(), SEND_MS)
    // Premier envoi dès que le GPS a répondu (ou au bout de 5 s).
    initialTimer = window.setTimeout(() => {
      initialTimer = null
      void report()
    }, 5000)
  }

  function stop(): void {
    runId++
    if (watchId !== null) navigator.geolocation.clearWatch(watchId)
    watchId = null
    if (timer !== null) window.clearInterval(timer)
    timer = null
    if (initialTimer !== null) window.clearTimeout(initialTimer)
    initialTimer = null
    window.removeEventListener('devicemotion', onMotion)
    position = previous = null
    battery = null
  }

  watch(
    [enabled, explorerId],
    ([on, id]) => {
      if (on && id) void start()
      else stop()
    },
    { immediate: true },
  )

  onUnmounted(stop)

  return { lastSentAt, gpsError, fallDetected, reportNow: () => report() }
}
