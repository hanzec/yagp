<template>
  <div class="ops-page settings-page">
    <PageActions v-if="!activeTab.startsWith('gost-')">
      <el-button type="primary" :loading="saving" :disabled="!ready || backupRunning" @click="saveSettings">
        保存设置
      </el-button>
    </PageActions>

    <div v-if="loading" class="ops-panel settings-state" role="status" aria-label="正在加载系统设置">
      <el-skeleton :rows="5" animated />
    </div>
    <div v-else-if="loadError" class="ops-panel settings-state settings-feedback" role="alert">
      <div><strong>无法加载系统设置</strong><p>{{ loadError }}</p></div>
      <el-button @click="loadSettings">重试</el-button>
    </div>

    <template v-else-if="ready">
      <div v-if="saveError" class="ops-panel settings-state settings-feedback" role="alert">
        <div><strong>设置保存失败</strong><p>{{ saveError }}</p></div>
      </div>

      <div class="settings-layout">
        <section class="ops-panel settings-workspace" aria-label="配置表单">
          <el-tabs v-model="activeTab" class="settings-tabs">
            <el-tab-pane name="config" label="面板品牌">
              <header class="settings-section-heading">
                <h2>品牌与显示</h2>
                <p>设置管理员看到的面板标识。</p>
              </header>
              <el-form :model="configForm" label-position="top" :disabled="saving" @submit.prevent="saveSettings">
                <div class="settings-fields">
                  <el-form-item label="站点标题" prop="siteTitle">
                    <el-input v-model="configForm.siteTitle" placeholder="yagp" />
                  </el-form-item>
                  <el-form-item label="Logo 地址" prop="logoUrl">
                    <el-input v-model.trim="configForm.logoUrl" inputmode="url" placeholder="https://example.com/logo.svg" />
                  </el-form-item>
                  <el-form-item class="settings-full-field" label="版权信息" prop="copyright">
                    <el-input v-model="configForm.copyright" placeholder="输入版权信息" />
                  </el-form-item>
                </div>
              </el-form>
            </el-tab-pane>

            <el-tab-pane name="email" label="通知管理">
              <header class="settings-section-heading">
                <h2>SMTP 邮件</h2>
                <p>填写邮件服务器和发件人信息，发送测试邮件验证连接。</p>
              </header>
              <el-form :model="emailForm" label-position="top" :disabled="saving" @submit.prevent="saveSettings">
                <div class="settings-fields">
                  <el-form-item label="SMTP 服务器" prop="host">
                    <el-input v-model.trim="emailForm.host" placeholder="smtp.example.com" />
                  </el-form-item>
                  <el-form-item label="SMTP 端口" prop="port">
                    <el-input-number v-model="emailForm.port" :min="1" :max="65535" :step="1" controls-position="right" placeholder="465 或 587" />
                  </el-form-item>
                  <el-form-item label="用户名" prop="username">
                    <el-input v-model="emailForm.username" autocomplete="off" />
                  </el-form-item>
                  <el-form-item label="密码" prop="password">
                    <el-input v-model="emailForm.password" type="password" show-password autocomplete="new-password" />
                  </el-form-item>
                  <el-form-item class="settings-full-field" label="发件人邮箱" prop="fromEmail">
                    <el-input v-model.trim="emailForm.fromEmail" type="email" placeholder="noreply@example.com" />
                  </el-form-item>
                </div>
              </el-form>
              <div class="settings-section-actions">
                <el-button :icon="Message" :disabled="saving" @click="openTestEmail">发送测试邮件</el-button>
              </div>

              <section class="settings-notification-channel" aria-labelledby="settings-bark-heading">
                <header class="settings-section-heading">
                  <h2 id="settings-bark-heading">Bark 推送</h2>
                  <p>使用 Bark App 中的服务器地址和设备密钥，支持自建服务器。</p>
                </header>
                <el-form :model="barkForm" label-position="top" :disabled="saving || testBarkSending" @submit.prevent="saveSettings">
                  <div class="settings-fields settings-bark-fields">
                    <el-form-item label="Bark 服务器地址" prop="serverUrl" :error="barkErrors.serverUrl">
                      <el-input
                        ref="barkServerInput"
                        v-model.trim="barkForm.serverUrl"
                        inputmode="url"
                        placeholder="https://api.day.app"
                        :aria-invalid="Boolean(barkErrors.serverUrl)"
                        @input="clearBarkError('serverUrl')"
                        @blur="checkBarkServerUrl"
                      />
                    </el-form-item>
                    <el-form-item label="Bark 设备密钥" prop="deviceKey" :error="barkErrors.deviceKey">
                      <el-input
                        ref="barkKeyInput"
                        v-model.trim="barkForm.deviceKey"
                        :type="barkDeviceKeyVisible ? 'text' : 'password'"
                        autocomplete="new-password"
                        :aria-invalid="Boolean(barkErrors.deviceKey)"
                        @input="clearBarkError('deviceKey')"
                      >
                        <template #append>
                          <el-button
                            :aria-label="barkDeviceKeyVisible ? '隐藏 Bark 设备密钥' : '显示 Bark 设备密钥'"
                            @click="barkDeviceKeyVisible = !barkDeviceKeyVisible"
                          >{{ barkDeviceKeyVisible ? '隐藏' : '显示' }}</el-button>
                        </template>
                      </el-input>
                    </el-form-item>
                  </div>
                </el-form>
                <div class="settings-section-actions">
                  <el-button :icon="Bell" :disabled="saving" :loading="testBarkSending" @click="testBark">发送测试推送</el-button>
                  <p v-if="testBarkError" class="settings-inline-error" role="alert">{{ testBarkError }}</p>
                </div>
              </section>
            </el-tab-pane>

            <el-tab-pane name="backup" label="数据库备份">
              <header class="settings-section-heading">
                <h2>数据库备份</h2>
                <p>配置备份策略，或手动创建一份当前数据库的备份。</p>
              </header>
              <div v-if="!backupSupported" class="settings-notice">
                <el-icon aria-hidden="true"><InfoFilled /></el-icon>
                <div>
                  <strong>由数据库服务管理备份</strong>
                  <p>面板内的自动备份和手动备份适用于 SQLite。</p>
                </div>
              </div>
              <template v-else>
                <el-form :model="backupForm" label-position="top" :disabled="saving || backupRunning" @submit.prevent="saveSettings">
                  <div class="settings-fields backup-fields">
                    <el-form-item label="自动备份" prop="autoBackup">
                      <el-switch v-model="backupForm.autoBackup" aria-label="自动备份" />
                      <span class="settings-field-hint">启用后每天生成一份备份。</span>
                    </el-form-item>
                    <el-form-item label="保留份数" prop="retentionCount" :error="backupRetentionError">
                      <el-input-number ref="backupRetentionInput" v-model="backupForm.retentionCount" :min="1" :max="100" :step="1" controls-position="right" @change="backupRetentionError = ''" />
                      <span class="settings-field-hint">保留最近生成的备份文件。</span>
                    </el-form-item>
                  </div>
                </el-form>
                <div class="settings-section-actions">
                  <el-button :icon="Coin" :loading="backupRunning" :disabled="saving" @click="createBackup">立即备份</el-button>
                </div>
              </template>
            </el-tab-pane>

            <el-tab-pane name="gost-ruleset" label="Clash 规则集" lazy>
              <header class="settings-section-heading">
                <h2>透明代理规则集订阅</h2>
                <p>添加订阅后，可在透明转发中组合多个规则集。</p>
              </header>
              <GostRulesetCatalog />
              <details class="legacy-ruleset" @toggle="legacyRulesetOpened ||= $event.currentTarget.open">
                <summary>默认规则集与旧节点同步</summary>
                <GostRulesetSettings v-if="legacyRulesetOpened" />
              </details>
            </el-tab-pane>
          </el-tabs>
        </section>

        <aside class="ops-panel settings-context" aria-label="当前配置说明">
          <div class="settings-context-icon" aria-hidden="true"><el-icon><component :is="context.icon" /></el-icon></div>
          <p class="settings-context-label ops-mono">{{ context.label }}</p>
          <h2>{{ context.title }}</h2>
          <p>{{ context.description }}</p>
          <dl>
            <div><dt>{{ context.factLabel }}</dt><dd>{{ context.factValue }}</dd></div>
          </dl>
        </aside>
      </div>
    </template>

    <PanelDialog
      v-model="testEmailVisible"
      title="发送测试邮件"
      description="使用当前邮件表单的连接参数发送测试邮件。"
      size="compact"
      destroy-on-close
    >
      <el-form
        id="settings-test-email"
        ref="testEmailFormRef"
        :model="testEmailForm"
        :rules="testEmailRules"
        label-position="top"
        :disabled="testEmailSending"
        @submit.prevent="confirmTestEmail"
      >
        <el-form-item label="收件人邮箱" prop="toEmail">
          <el-input v-model.trim="testEmailForm.toEmail" type="email" placeholder="admin@example.com" />
        </el-form-item>
        <p v-if="testEmailError" class="settings-inline-error" role="alert">{{ testEmailError }}</p>
      </el-form>
      <template #footer>
        <el-button @click="testEmailVisible = false">取消</el-button>
        <el-button type="primary" native-type="submit" form="settings-test-email" :loading="testEmailSending">发送</el-button>
      </template>
    </PanelDialog>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { Bell, Coin, Connection, InfoFilled, Message, Monitor } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import PanelDialog from '@/components/PanelDialog.vue'
import { confirmPanelAction, validatePanelForm } from '@/utils/panel-dialog'
import { backupSystem, getSystemConfig, sendTestBark, sendTestEmail, updateSystemConfig } from '@/api/system'
import GostRulesetSettings from '@/components/GostRulesetSettings.vue'
import GostRulesetCatalog from '@/components/GostRulesetCatalog.vue'
import PageActions from '@/components/PageActions.vue'
import { useSystemStore } from '@/store/system'

const systemStore = useSystemStore()
const activeTab = ref('config')
const legacyRulesetOpened = ref(false)
const loading = ref(true)
const saving = ref(false)
const loadError = ref('')
const saveError = ref('')
const backupSupported = ref(false)
const backupRunning = ref(false)
const backupRetentionInput = ref(null)
const backupRetentionError = ref('')
const barkServerInput = ref(null)
const barkKeyInput = ref(null)
const testEmailVisible = ref(false)
const testEmailSending = ref(false)
const testEmailError = ref('')
const testEmailFormRef = ref()
const barkDeviceKeyVisible = ref(false)
const testBarkSending = ref(false)
const testBarkError = ref('')
const ready = computed(() => !loading.value && !loadError.value)

const configForm = reactive({ siteTitle: '', logoUrl: '', copyright: '' })
const emailForm = reactive({ host: '', port: undefined, username: '', password: '', fromEmail: '' })
const barkForm = reactive({ serverUrl: '', deviceKey: '' })
const barkErrors = reactive({ serverUrl: '', deviceKey: '' })
const backupForm = reactive({ autoBackup: false, retentionCount: 7 })
const testEmailForm = reactive({ toEmail: '' })
const testEmailRules = {
  toEmail: [
    { required: true, message: '请输入收件人邮箱', trigger: 'blur' },
    { type: 'email', message: '请输入有效的邮箱地址', trigger: 'blur' }
  ]
}
let savedLogSettings

const context = computed(() => {
  if (activeTab.value === 'email') {
    return {
      icon: Bell, label: 'NOTIFICATIONS', title: '连接验证',
      description: '测试邮件和推送使用当前输入的连接参数。选择「保存设置」以应用修改。',
      factLabel: '通知渠道', factValue: 'SMTP 邮件、Bark 推送'
    }
  }
  if (activeTab.value === 'backup') {
    return {
      icon: Coin, label: 'BACKUP', title: '备份方式',
      description: backupSupported.value ? 'SQLite 备份文件存放在面板服务的 backups 目录。' : '请使用数据库服务提供的工具创建和管理备份。',
      factLabel: '管理方式', factValue: backupSupported.value ? '面板内备份' : '数据库服务'
    }
  }
  if (activeTab.value === 'gost-ruleset') {
    return {
      icon: Connection, label: 'BYPASS', title: '在 Gost 中使用规则集',
      description: '选择了规则集的透明隧道会自动同步订阅。手工配置的旧节点可使用默认规则集对应的 Gost 配置。',
      factLabel: 'Gost 第一跳配置', factValue: 'bypass: yagp-transparent-proxy'
    }
  }
  return {
    icon: Monitor, label: 'IDENTITY', title: '显示预览',
    description: '站点标题和 Logo 保存后会应用到控制台导航。',
    factLabel: '站点标题', factValue: configForm.siteTitle || systemStore.siteTitle
  }
})

async function loadSettings() {
  loading.value = true
  loadError.value = ''
  try {
    const { data } = await getSystemConfig()
    Object.assign(configForm, data.config)
    Object.assign(emailForm, data.email, { port: data.email.port || undefined })
    Object.assign(barkForm, data.bark)
    Object.assign(backupForm, { autoBackup: data.backup.autoBackup, retentionCount: data.backup.retentionCount })
    savedLogSettings = data.log
    backupSupported.value = data.backup.supported
  } catch (error) {
    loadError.value = error.response?.data?.message || '请重新获取当前配置后再编辑。'
  } finally {
    loading.value = false
  }
}

async function saveSettings() {
  if (!ready.value || saving.value || backupRunning.value) return
  if (backupSupported.value && backupForm.retentionCount == null) {
    activeTab.value = 'backup'
    backupRetentionError.value = '请填写备份保留份数'
    await nextTick()
    backupRetentionInput.value?.focus()
    return
  }
  if (!validateBarkConfig()) {
    activeTab.value = 'email'
    await focusBarkError()
    return
  }

  saving.value = true
  saveError.value = ''
  const config = { ...configForm }
  try {
    await updateSystemConfig({
      config,
      email: { ...emailForm, port: emailForm.port ?? 0 },
      bark: { ...barkForm },
      log: savedLogSettings,
      backup: { ...backupForm }
    })
  } catch (error) {
    saveError.value = error.response?.data?.message || '输入内容仍在表单中，可以再次保存。'
    return
  } finally {
    saving.value = false
  }
  systemStore.applyBranding(config)
  ElMessage.success('设置已保存')
}

function openTestEmail() {
  if (!emailForm.host || !emailForm.port || !emailForm.fromEmail) {
    ElMessage.warning('请先填写 SMTP 服务器、端口和发件人邮箱')
    return
  }
  testEmailForm.toEmail = emailForm.fromEmail
  testEmailError.value = ''
  testEmailVisible.value = true
}

async function confirmTestEmail() {
  if (testEmailSending.value || !await validatePanelForm(testEmailFormRef.value)) return
  testEmailSending.value = true
  testEmailError.value = ''
  try {
    await sendTestEmail({ ...emailForm, toEmail: testEmailForm.toEmail })
    testEmailVisible.value = false
    ElMessage.success('测试邮件已发送')
  } catch (error) {
    testEmailError.value = error.response?.data?.message || '发送失败，请核对 SMTP 连接和发件人配置。'
  } finally {
    testEmailSending.value = false
  }
}

function clearBarkError(field) {
  barkErrors[field] = ''
  testBarkError.value = ''
}

function checkBarkServerUrl() {
  const { serverUrl } = barkForm
  if (!serverUrl) return
  if (new TextEncoder().encode(serverUrl).length > 2048) {
    barkErrors.serverUrl = 'Bark 服务器地址过长（最多 2048 字节）'
    return
  }
  barkErrors.serverUrl = isBarkServerUrl(serverUrl) ? '' : '请输入不含账号信息、查询参数和片段的 HTTP(S) 地址'
}

function isBarkServerUrl(value) {
  if (!/^https?:\/\/[^/@]+(?:\/|$)/i.test(value) || /[\s\\?#]/.test(value)) return false
  try {
    return Boolean(new URL(value).hostname)
  } catch {
    return false
  }
}

function validateBarkConfig(required = false) {
  const configured = required || barkForm.serverUrl || barkForm.deviceKey
  barkErrors.serverUrl = configured && !barkForm.serverUrl ? '请输入 Bark 服务器地址' : ''
  barkErrors.deviceKey = configured && !barkForm.deviceKey ? '请输入 Bark 设备密钥' : ''
  checkBarkServerUrl()
  if (new TextEncoder().encode(barkForm.deviceKey).length > 255) {
    barkErrors.deviceKey = 'Bark 设备密钥过长（最多 255 字节）'
  }
  return !barkErrors.serverUrl && !barkErrors.deviceKey
}

async function focusBarkError() {
  await nextTick()
  const input = barkErrors.serverUrl ? barkServerInput.value : barkKeyInput.value
  input?.focus()
}

async function testBark() {
  if (saving.value || testBarkSending.value) return
  if (!validateBarkConfig(true)) {
    await focusBarkError()
    return
  }
  testBarkSending.value = true
  testBarkError.value = ''
  try {
    await sendTestBark({ ...barkForm })
    ElMessage.success('Bark 测试推送已发送')
  } catch (error) {
    testBarkError.value = error.response?.data?.message || '发送失败，请核对 Bark 服务器地址和设备密钥。'
  } finally {
    testBarkSending.value = false
  }
}

async function createBackup() {
  try {
    await confirmPanelAction('将创建一份当前数据库的备份。', '立即备份', {
      confirmButtonText: '创建备份',
      cancelButtonText: '取消',
      type: 'warning'
    })
  } catch {
    return
  }

  backupRunning.value = true
  try {
    await backupSystem()
    ElMessage.success('数据库备份已创建')
  } catch {
    // The request layer displays the server error.
  } finally {
    backupRunning.value = false
  }
}

onMounted(loadSettings)
</script>

<style scoped>
.settings-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(220px, 280px);
  align-items: start;
  gap: var(--ops-section-gap);
  min-width: 0;
}

.settings-workspace { min-width: 0; padding: 4px var(--ops-card-padding) var(--ops-card-padding); }
.settings-tabs :deep(.el-tabs__header) { margin-bottom: 24px; }
.settings-tabs :deep(.el-tabs__item) { min-height: 48px; font-weight: var(--ops-weight-semibold); }

.settings-section-heading { margin-bottom: 24px; }
.settings-section-heading h2 { margin: 0 0 8px; font-size: var(--ops-text-title); font-weight: var(--ops-weight-semibold); }
.settings-section-heading p { margin: 0; color: var(--ops-muted); font-size: var(--ops-text-body); }
.legacy-ruleset > summary { cursor: pointer; margin-bottom: 16px; }

.settings-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 4px 20px; }
.settings-full-field { grid-column: 1 / -1; }
.settings-fields :deep(.el-input-number) { width: 100%; }
.settings-bark-fields :deep(.el-form-item__error) { position: static; }
.backup-fields :deep(.el-form-item__content) { align-items: flex-start; flex-direction: column; }
.settings-field-hint { color: var(--ops-muted); line-height: 1.5; }
.settings-section-actions { margin-top: 4px; padding-top: 16px; border-top: 1px solid var(--ops-border); }
.settings-section-actions .settings-inline-error { margin-top: 12px; }
.settings-notification-channel { margin-top: 24px; padding-top: 24px; border-top: 1px solid var(--ops-border); }

.settings-context { padding: var(--ops-card-padding); }

.settings-context-icon {
  display: grid;
  width: 40px;
  height: 40px;
  place-items: center;
  border: 1px solid var(--ops-border);
  border-radius: var(--ops-radius-inset);
  background: var(--ops-inset);
  color: var(--ops-accent);
  font-size: var(--ops-text-title);
}

.settings-context .settings-context-label {
  margin: 16px 0 4px;
  font-size: var(--ops-text-xs);
  font-weight: var(--ops-weight-semibold);
  letter-spacing: .12em;
}

.settings-context h2 { margin: 0; font-size: var(--ops-text-title); font-weight: var(--ops-weight-semibold); }
.settings-context p { margin: 8px 0 0; color: var(--ops-muted); font-size: var(--ops-text-body); }
.settings-context dl { margin: 20px 0 0; padding-top: 16px; border-top: 1px solid var(--ops-border); }
.settings-context dt { color: var(--ops-muted); font-size: var(--ops-text-xs); }
.settings-context dd { margin: 4px 0 0; font-weight: var(--ops-weight-semibold); overflow-wrap: anywhere; }

.settings-state { padding: var(--ops-card-padding); }

.settings-feedback {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  color: var(--ops-warning);
}

.settings-feedback p { margin: 4px 0 0; color: var(--ops-muted); }

.settings-notice {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 16px;
  border: 1px solid var(--ops-border);
  border-radius: var(--ops-radius-inset);
  background: var(--ops-inset);
}

.settings-notice > .el-icon { margin-top: 3px; color: var(--ops-accent); }
.settings-notice p { margin: 4px 0 0; color: var(--ops-muted); }
.settings-inline-error { margin: 0; color: var(--ops-danger); }

@media (max-width: 960px) {
  .settings-layout { grid-template-columns: minmax(0, 1fr); }
}

@media (max-width: 600px) {
  .settings-fields { grid-template-columns: minmax(0, 1fr); }
  .settings-fields :deep(.el-input__wrapper) { min-height: 44px; }
  .settings-notification-channel .el-button { min-height: 44px; }
  .settings-workspace { padding-inline: 16px; }
  .settings-tabs :deep(.el-tabs__item) { padding-inline: 8px; }
  .settings-context { padding: 16px; }
}
</style>
