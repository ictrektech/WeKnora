import assert from 'node:assert/strict'
import test from 'node:test'
import { citationInterval, cueCitation } from './audioCitation'

test('time locators are milliseconds, zero start may be omitted', () => {
  assert.equal(citationInterval([{type:'time',start_ms:-1,end_ms:30},{type:'time',start_ms:12,end_ms:12}]), undefined)
  assert.equal(citationInterval([{type:'time', end_ms:1250}])?.end, 1.25)
})

test('a new citation cancels a pending seek and pauses only once at the end', async () => {
  let pauses = 0
  const media = Object.assign(new EventTarget(), {currentTime:0, readyState:0, duration:60,
    play:async () => {}, pause:() => { pauses++ }}) as unknown as HTMLAudioElement
  cueCitation(media, 2, 3, assert.fail).dispose()
  const cue = cueCitation(media, 15, 20, assert.fail)
  media.dispatchEvent(new Event('loadedmetadata'))
  assert.equal(media.currentTime, 15)
  await cue.play()
  media.currentTime = 20.2
  media.dispatchEvent(new Event('timeupdate'))
  assert.equal(media.currentTime, 20)
  media.currentTime = 21
  media.dispatchEvent(new Event('timeupdate'))
  assert.equal(pauses, 2)
  assert.equal(media.currentTime, 21)
  cue.dispose()
})

test('explicit navigation cancels excerpt stop and does not start paused media', async () => {
  let plays = 0
  const media = Object.assign(new EventTarget(), {currentTime:0, readyState:1, duration:60,
    play:async () => { plays++ }, pause:assert.fail}) as unknown as HTMLAudioElement
  const cue = cueCitation(media, 2, 3, assert.fail)
  cue.jump(0)
  assert.equal(plays, 0)
  await cue.play()
  cue.jump(5)
  media.dispatchEvent(new Event('timeupdate'))
  assert.equal(media.currentTime, 5)
  assert.equal(plays, 1)
})
