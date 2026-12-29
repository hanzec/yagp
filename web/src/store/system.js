import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getPublicSystemConfig } from '@/api/system'

export const defaultLogoUrl = '/favicon.svg'
const defaultSiteTitle = 'yagp'
const previousDefaultLogoUrl = 'https://gost.run/images/gost.png'

function logoOverride(url) {
    return url === previousDefaultLogoUrl ? '' : (url || '')
}

function cacheBranding(key, value) {
    try {
        if (value) localStorage.setItem(key, value)
        else localStorage.removeItem(key)
    } catch {
        // A failed cache write must not interrupt a successful settings update.
    }
}

export const useSystemStore = defineStore('system', () => {
    const siteTitle = ref(localStorage.getItem('siteTitle') || defaultSiteTitle)
    const logoUrl = ref(logoOverride(localStorage.getItem('logoUrl')))
    const copyright = ref(localStorage.getItem('copyright') || '')
    const version = ref('')
    document.title = siteTitle.value

    function applyBranding(config) {
        if (config.siteTitle !== undefined) {
            siteTitle.value = config.siteTitle || defaultSiteTitle
            document.title = siteTitle.value
            cacheBranding('siteTitle', config.siteTitle)
        }

        logoUrl.value = logoOverride(config.logoUrl)
        cacheBranding('logoUrl', logoUrl.value)

        if (config.copyright !== undefined) {
            copyright.value = config.copyright || ''
            cacheBranding('copyright', copyright.value)
        }
    }

    async function fetchSystemConfig() {
        try {
            const { data } = await getPublicSystemConfig()
            if (!data) return
            version.value = data.version || ''
            applyBranding(data)
        } catch (error) {
            console.error('获取系统配置失败:', error)
        }
    }

    return { siteTitle, logoUrl, copyright, version, applyBranding, fetchSystemConfig }
})
