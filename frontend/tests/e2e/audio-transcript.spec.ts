import { expect, test } from '@playwright/test'

test('play through citation, seek, navigate, isolate excerpt and stop on citation change', async ({ page }) => {
  // PCM silence exercises the browser media clock, including native seek events.
  const wav = Buffer.alloc(44 + 75 * 8000, 128)
  wav.write('RIFF')
  wav.writeUInt32LE(wav.length - 8, 4)
  wav.write('WAVEfmt ', 8)
  wav.writeUInt32LE(16, 16)
  wav.writeUInt16LE(1, 20)
  wav.writeUInt16LE(1, 22)
  wav.writeUInt32LE(8000, 24)
  wav.writeUInt32LE(8000, 28)
  wav.writeUInt16LE(1, 32)
  wav.writeUInt16LE(8, 34)
  wav.write('data', 36)
  wav.writeUInt32LE(wav.length - 44, 40)
  await page.route('**/meeting.wav', route => route.fulfill({ contentType: 'audio/wav', body: wav }))
  let failOnce = false
  await page.route('**/chunks/doc?*', route => {
    if (failOnce) {
      failOnce = false
      return route.fulfill({ status: 500, json: { success: false } })
    }
    const page = Number(new URL(route.request().url()).searchParams.get('page'))
    const data = Array.from({ length: 25 }, (_, index) => {
      const i = (page - 1) * 25 + index
      return { knowledge_id: 'doc', content: 'sentence ' + i,
        source_locators: [{ type: 'time', start_ms: i * 1000, end_ms: (i + 1) * 1000 }] }
    })
    return route.fulfill({ json: { success: true, data, total: 75, page, page_size: 25 } })
  })
  await page.route('**/audio-test', route => route.fulfill({ contentType: 'text/html',
    body: '<div id="root"></div><script type="module" src="/tests/e2e/audioFixture.ts"></script>' }))
  await page.goto('/audio-test')
  const media = page.locator('audio')
  const current = page.locator('[aria-current=true]')
  const action = (name: string) => page.getByRole('button', { name: 'preview.' + name })
  await expect(media).toHaveJSProperty('currentTime', 2)
  await expect(current).toContainText('sentence 2')
  await action('previousSentence').click()
  await expect(media).toHaveJSProperty('currentTime', 1)
  await expect(media).toHaveJSProperty('paused', true)
  await action('nextSentence').click()
  await media.evaluate((a: HTMLAudioElement) => a.play())
  await expect(current).toContainText('sentence 3')
  await expect(media).toHaveJSProperty('paused', false)
  await expect(page.locator('.caption:has(strong)')).toContainText('sentence 2')
  await media.evaluate((a: HTMLAudioElement) => { a.pause(); a.currentTime = 74 })
  await expect(current).toContainText('sentence 74')
  await expect(action('nextSentence')).toBeDisabled()
  await action('backToCitation').click()
  await expect(current).toContainText('sentence 2')
  await page.locator('.caption').filter({ hasText: 'sentence 0' }).click()
  await expect(action('previousSentence')).toBeDisabled()
  await action('playCitation').click()
  await expect(media).toHaveJSProperty('currentTime', 3)
  await expect(media).toHaveJSProperty('paused', true)
  await media.evaluate((a: HTMLAudioElement) => a.play())
  failOnce = true
  await page.evaluate(() => { (window as any).playerState.start = 12 })
  await expect(media).toHaveJSProperty('paused', true)
  await expect(media).toHaveJSProperty('currentTime', 12)
  await action('retry').click()
  await expect(current).toContainText('sentence 12')
  await expect(page.locator('.caption')).toHaveCount(11)
  await media.evaluate((a: HTMLAudioElement) => a.play())
  await page.evaluate(() => { (window as any).playerState.active = false })
  await expect(media).toHaveJSProperty('paused', true)
  await page.evaluate(() => { Object.assign((window as any).playerState, { start: -1, active: true }) })
  await expect(page.getByText('preview.noAudioTime')).toBeVisible()
  await expect(page.locator('.caption')).toHaveCount(0)
})
