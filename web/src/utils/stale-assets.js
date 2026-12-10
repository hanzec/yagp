export function watchForStaleAssets(entryURL) {
  let checking = false
  window.addEventListener('vite:preloadError', async () => {
    if (checking) return
    checking = true
    try {
      const response = await fetch(entryURL, { method: 'HEAD', cache: 'no-store' })
      if (response.status === 404) {
        window.location.reload()
        return
      }
    } catch {
      // A network failure cannot confirm the running build has been replaced.
    }
    checking = false
  })
}
