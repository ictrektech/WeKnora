import type { SourceLocator } from './sourceLocator'

export function citationInterval(locators: SourceLocator[]) {
  const loc = locators.find(l => l.type === 'time' && Number.isFinite(l.start_ms ?? 0)
    && (l.start_ms ?? 0) >= 0 && Number.isFinite(l.end_ms) && l.end_ms! > (l.start_ms ?? 0))
  if (!loc) return
  return { start: (loc.start_ms ?? 0) / 1000, end: loc.end_ms! / 1000, quote: loc.quote }
}

// The native play control can continue past the citation once the stop fires.
export function cueCitation(audio: HTMLAudioElement, start: number, end: number, unavailable: () => void) {
  let armed = false
  const stop = () => {
    if (!armed || audio.currentTime < end) return
    armed = false
    audio.pause()
    audio.currentTime = end
  }
  const seek = () => {
    if (Number.isFinite(audio.duration) && start >= audio.duration) {
      unavailable()
      return
    }
    audio.currentTime = start
  }
  if (audio.readyState >= 1) seek()
  else audio.addEventListener('loadedmetadata', seek, { once: true })
  audio.addEventListener('timeupdate', stop)
  return {
    play() {
      armed = true
      if (audio.readyState >= 1) seek()
      return audio.play()
    },
    dispose() {
      audio.removeEventListener('loadedmetadata', seek)
      audio.removeEventListener('timeupdate', stop)
      audio.pause()
    },
  }
}
