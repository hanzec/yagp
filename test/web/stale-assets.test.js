// @vitest-environment node
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { watchForStaleAssets } from '@/utils/stale-assets'

const entryURL = 'https://panel.example.test/assets/index-old.js'
let page
let send

beforeEach(() => {
  page = Object.assign(new EventTarget(), { location: { reload: vi.fn() } })
  send = vi.fn()
  vi.stubGlobal('window', page)
  vi.stubGlobal('fetch', send)
  watchForStaleAssets(entryURL)
})

afterEach(() => vi.unstubAllGlobals())

it('reloads once when the running build no longer exists', async () => {
  send.mockResolvedValue({ status: 404 })
  page.dispatchEvent(new Event('vite:preloadError'))
  page.dispatchEvent(new Event('vite:preloadError'))

  await vi.waitFor(() => expect(page.location.reload).toHaveBeenCalledTimes(1))
  page.dispatchEvent(new Event('vite:preloadError'))
  expect(send).toHaveBeenCalledExactlyOnceWith(entryURL, { method: 'HEAD', cache: 'no-store' })
})

it.each([200, 401, 502, 'offline'])('leaves the page open when the entry check returns %s', async (status) => {
  const response = status === 'offline' ? Promise.reject(new TypeError('offline')) : Promise.resolve({ status })
  send.mockReturnValue(response)
  page.dispatchEvent(new Event('vite:preloadError'))
  await response.catch(() => {})

  expect(page.location.reload).not.toHaveBeenCalled()
  page.dispatchEvent(new Event('vite:preloadError'))
  expect(send).toHaveBeenCalledTimes(2)
  await response.catch(() => {})
})
