import { onUnmounted, shallowRef } from 'vue'

interface OrientationEventIOS extends DeviceOrientationEvent {
  webkitCompassHeading?: number
}

interface OrientationCtor {
  requestPermission?: () => Promise<'granted' | 'denied'>
}

export function useCompass() {
  const heading = shallowRef<number | null>(null)
  const state = shallowRef<'off' | 'on' | 'denied' | 'unsupported'>(
    typeof window !== 'undefined' && 'DeviceOrientationEvent' in window ? 'off' : 'unsupported',
  )

  let pending: number | null = null
  let frame: number | null = null
  let eventName: 'deviceorientationabsolute' | 'deviceorientation' | null = null
  let mounted = true

  function onOrientation(e: Event): void {
    const o = e as OrientationEventIOS
    let h: number | null = null
    if (typeof o.webkitCompassHeading === 'number') h = o.webkitCompassHeading
    else if (o.absolute && typeof o.alpha === 'number') h = (360 - o.alpha) % 360
    if (h === null) return
    pending = h
    if (frame === null) {
      frame = requestAnimationFrame(() => {
        frame = null
        if (pending === null) return
        const prev = heading.value
        const delta = prev === null ? 360 : Math.abs(((pending - prev + 540) % 360) - 180)
        if (delta >= 2) heading.value = Math.round(pending)
      })
    }
  }

  async function enable(): Promise<void> {
    if (state.value === 'unsupported') return
    const ctor = window.DeviceOrientationEvent as unknown as OrientationCtor
    if (typeof ctor.requestPermission === 'function') {
      try {
        if ((await ctor.requestPermission()) !== 'granted') {
          if (mounted) state.value = 'denied'
          return
        }
      } catch {
        if (mounted) state.value = 'denied'
        return
      }
    }
    if (!mounted) return
    disable()
    eventName = 'ondeviceorientationabsolute' in window ? 'deviceorientationabsolute' : 'deviceorientation'
    window.addEventListener(eventName, onOrientation)
    state.value = 'on'
  }

  function disable(): void {
    if (eventName) window.removeEventListener(eventName, onOrientation)
    eventName = null
    if (frame !== null) cancelAnimationFrame(frame)
    frame = null
    heading.value = null
    if (state.value === 'on') state.value = 'off'
  }

  let resumeOnShow = false
  function onVisibility(): void {
    if (document.hidden) {
      resumeOnShow = state.value === 'on'
      if (resumeOnShow) disable()
    } else if (resumeOnShow) {
      resumeOnShow = false
      void enable()
    }
  }
  document.addEventListener('visibilitychange', onVisibility)

  onUnmounted(() => {
    mounted = false
    document.removeEventListener('visibilitychange', onVisibility)
    disable()
  })

  return { heading, state, enable, disable }
}
