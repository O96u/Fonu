import { computed, ref } from 'vue'
import { api } from '../api/client'
import { fetchRecentReleases, isNewerVersion, isValidVersion, normalizeVersion, pickReleaseNotes, releaseChannelNotes, type ReleaseNote } from '../utils/version'

// Layout and About must observe the same result, including manual checks.
const currentVersion = ref(normalizeVersion(__APP_VERSION__))
const remoteNotes = ref<ReleaseNote[] | null>(null)
const checking = ref(false)
const checkFailed = ref(false)
let lastAttempt = 0
let inFlight: Promise<void> | null = null
const channelNotes = computed(() => releaseChannelNotes(remoteNotes.value ?? [], currentVersion.value))
const latest = computed(() => channelNotes.value[0])
const hasUpdate = computed(() => !checkFailed.value && !!latest.value && isNewerVersion(latest.value.version, currentVersion.value))
const fromGitHub = computed(() => !checkFailed.value && !!latest.value)
const notes = computed(() => pickReleaseNotes(remoteNotes.value ?? [], currentVersion.value, 5))
const statusLabel = computed(() => checking.value ? '检查中…' : checkFailed.value ? '检查更新失败' : hasUpdate.value ? '有新版本' : fromGitHub.value ? '已是最新' : '未确认更新')

function refreshVersion(force = false): Promise<void> {
  if (inFlight) return inFlight
  if (!force && lastAttempt && Date.now() - lastAttempt < (checkFailed.value ? 60_000 : 15 * 60_000)) return Promise.resolve()
  checking.value = true
  inFlight = (async () => {
    try {
      try {
        const { version } = await api.getVersion()
        const clean = normalizeVersion(version ?? '')
        if (isValidVersion(clean)) currentVersion.value = clean
      } catch { /* retain last known installed version */ }
      const remote = await fetchRecentReleases(30)
      if (remote?.length) {
        remoteNotes.value = remote
        checkFailed.value = !releaseChannelNotes(remote, currentVersion.value).length
      } else {
        checkFailed.value = true
      }
    } catch {
      checkFailed.value = true
    } finally {
      lastAttempt = Date.now()
      checking.value = false
    }
  })().finally(() => { inFlight = null })
  return inFlight
}

export function useVersionUpdate() {
  return { currentVersion, notes, latest, hasUpdate, fromGitHub, checking, checkFailed, statusLabel, refreshVersion }
}
