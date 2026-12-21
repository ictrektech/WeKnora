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
  const seek = (position = start) => {
    if (Number.isFinite(audio.duration) && position >= audio.duration) {
      unavailable()
      return false
    }
    audio.currentTime = position
    return true
  }
  const initialize = () => seek()
  const onSeek = () => {
    if (audio.currentTime < start || audio.currentTime >= end) armed = false
  }
  audio.addEventListener('seeking', onSeek)
  if (audio.readyState >= 1) initialize()
  else audio.addEventListener('loadedmetadata', initialize, { once: true })
  audio.addEventListener('timeupdate', stop)
  return {
    jump(position: number) {
      armed = false
      seek(position)
    },
    play() {
      armed = true
      if (audio.readyState >= 1 && !seek()) return Promise.resolve()
      return audio.play()
    },
    dispose() {
      audio.removeEventListener('loadedmetadata', initialize)
      audio.removeEventListener('timeupdate', stop)
      audio.removeEventListener('seeking', onSeek)
      audio.pause()
    },
  }
}
