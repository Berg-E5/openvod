<script setup lang="ts">
import { reactive, ref } from 'vue';
import {
  CheckCircle2,
  Code2,
  Copy,
  FileCode,
  KeyRound,
  Plus,
  Save,
  Settings,
  Shield,
  Store,
  Trash2,
  Upload,
  UserCog,
} from 'lucide-vue-next';
import { adminApi, type MigrationReport, type PluginState, type StoreAppItem, type ThemeFileEntry, type ThemeManifest } from '../api/client';
import {
  activeTab,
  activeTheme,
  adminAccounts,
  auditLogs,
  availableThemes,
  confirmAction,
  currentUser,
  isSuperAdmin,
  load2FASetup,
  navigate,
  originURL,
  pluginStates,
  refreshAll,
  storeApps,
  themeForm,
  toastError,
  toastSuccess,
  totpInfo,
} from '../stores/adminStore';
import BaseDrawer from '../components/ui/BaseDrawer.vue';
import BaseSwitch from '../components/ui/BaseSwitch.vue';

// --- Store & MacCMS Migrator ---
const showMigrator = ref(false);
const migratorForm = reactive({
  mysql_dsn: '',
  table_prefix: 'mac_',
  snapshot_json: '',
  dry_run: true,
  migrate_users: false,
  limit: 0,
});
const migratorResult = ref<MigrationReport | null>(null);

async function installApp(app: StoreAppItem) {
  try {
    await adminApi.installStorePlugin(app.id);
    toastSuccess(`插件「${app.name}」安装并激活成功！`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function uninstallPlugin(id: string) {
  if (!(await confirmAction({ title: '卸载 Goja 插件', message: `确认卸载插件「${id}」？卸载后其路由与钩子将立即停用。`, danger: true, confirmText: '确认卸载' }))) return;
  try {
    await adminApi.uninstallPlugin(id);
    toastSuccess(`插件 ${id} 已卸载`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function runMigrator() {
  try {
    migratorResult.value = null;
    const res = await adminApi.callPluginAdmin<MigrationReport>('maccms-v10-migrator', '/run', { ...migratorForm });
    migratorResult.value = res;
    toastSuccess(res.dry_run ? '苹果CMS 迁移演练预览完成（未写库）' : `正式迁移完成：新增 ${res.videos_created} 部影片 / ${res.episodes_imported} 条剧集`);
    if (!res.dry_run) await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

function copyText(text: string) {
  navigator.clipboard?.writeText(text);
  toastSuccess(`已复制：${text}`);
}

// --- Goja Plugins ---
const configPlugin = ref<PluginState | null>(null);
const pluginConfigText = ref('{}');

async function uploadPluginZip(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  try {
    const m = await adminApi.uploadPluginZip(file);
    toastSuccess(`Goja 插件「${m.name}」上传安装并激活成功！`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function togglePlugin(p: PluginState, val: boolean) {
  try {
    await adminApi.togglePlugin(p.manifest.id, val);
    p.is_enabled = val;
    toastSuccess(`插件 ${p.manifest.id} 已${val ? '启用' : '停用'}`);
  } catch (err) {
    toastError(err);
  }
}

function openPluginConfig(p: PluginState) {
  configPlugin.value = p;
  const cur = p.config_values && Object.keys(p.config_values).length ? p.config_values : null;
  if (!cur && p.manifest.id === 'tvbox-source') {
    pluginConfigText.value = JSON.stringify(
      { access_token: '', site_name: '', page_size: 20 },
      null,
      2,
    );
  } else {
    pluginConfigText.value = JSON.stringify(cur ?? {}, null, 2);
  }
}

async function savePluginConfig() {
  if (!configPlugin.value) return;
  try {
    const parsed = JSON.parse(pluginConfigText.value);
    await adminApi.updatePluginConfig(configPlugin.value.manifest.id, parsed);
    configPlugin.value = null;
    toastSuccess('插件配置已保存并热重载');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Themes ---
async function uploadThemeZip(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  input.value = '';
  try {
    const m = await adminApi.uploadThemeZip(file);
    toastSuccess(`主题「${m.name}」上传安装成功！`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function activateTheme(id: string) {
  try {
    await adminApi.activateTheme(id);
    toastSuccess(`主题 ${id} 已热切换生效`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function saveThemeConfig() {
  if (!activeTheme.value) return;
  try {
    await adminApi.saveThemeSettings(activeTheme.value.id, { ...themeForm });
    toastSuccess('主题可视化配置已即时同步至前台');
  } catch (err) {
    toastError(err);
  }
}

// --- V2.0 Online Theme Template File Editor ---
const editorTheme = ref<ThemeManifest | null>(null);
const editorFiles = ref<ThemeFileEntry[]>([]);
const editorCurrentPath = ref('');
const editorContent = ref('');
const editorLoading = ref(false);
const editorSaving = ref(false);

async function openThemeEditor(t: ThemeManifest) {
  editorTheme.value = t;
  editorFiles.value = [];
  editorCurrentPath.value = '';
  editorContent.value = '';
  editorLoading.value = true;
  try {
    const res = await adminApi.listThemeFiles(t.id);
    editorFiles.value = res.items ?? [];
    const first = editorFiles.value.find((f) => f.path === 'layouts/base.html') || editorFiles.value[0];
    if (first) await selectThemeFile(first.path);
  } catch (err) {
    toastError(err);
  } finally {
    editorLoading.value = false;
  }
}

async function selectThemeFile(relPath: string) {
  if (!editorTheme.value) return;
  editorCurrentPath.value = relPath;
  editorLoading.value = true;
  try {
    const res = await adminApi.readThemeFile(editorTheme.value.id, relPath);
    editorContent.value = res.content;
  } catch (err) {
    toastError(err);
  } finally {
    editorLoading.value = false;
  }
}

async function saveThemeFile() {
  if (!editorTheme.value || !editorCurrentPath.value) return;
  editorSaving.value = true;
  try {
    await adminApi.writeThemeFile(editorTheme.value.id, editorCurrentPath.value, editorContent.value);
    toastSuccess(`模板文件 ${editorCurrentPath.value} 已保存并实时热重载！`);
  } catch (err) {
    toastError(err);
  } finally {
    editorSaving.value = false;
  }
}

function handleEditorKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault();
    void saveThemeFile();
  }
}

// --- Security 2FA, Password & Multi-Admin RBAC ---
const pwdForm = reactive({ old_password: '', new_password: '' });
const totpVerifyCode = ref('');
const newAdminForm = reactive({ username: '', email: '', nickname: '', password: '', role: 'editor' });

async function createAdminAcc() {
  try {
    const u = await adminApi.createAdmin({ ...newAdminForm });
    Object.assign(newAdminForm, { username: '', email: '', nickname: '', password: '', role: 'editor' });
    toastSuccess(`后台管理员「${u.username}」(${u.role}) 创建成功！`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function changeAdminRole(id: number, role: string) {
  try {
    const u = await adminApi.updateAdminRole(id, role);
    toastSuccess(`账号「${u.username}」角色已更新为 ${role}`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function changePassword() {
  try {
    await adminApi.changePassword(pwdForm.old_password, pwdForm.new_password);
    pwdForm.old_password = '';
    pwdForm.new_password = '';
    toastSuccess('管理员登录密码已更新');
  } catch (err) {
    toastError(err);
  }
}

async function enable2FA() {
  try {
    await adminApi.enable2FA(totpVerifyCode.value);
    totpVerifyCode.value = '';
    toastSuccess('2FA 双因素认证已开启');
    await load2FASetup();
  } catch (err) {
    toastError(err);
  }
}

async function disable2FA() {
  try {
    await adminApi.disable2FA(totpVerifyCode.value);
    totpVerifyCode.value = '';
    toastSuccess('2FA 已关闭');
    await load2FASetup();
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <!-- 1. Official Plugin Marketplace -->
  <section v-if="activeTab === 'store'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>官方插件应用商店</h1>
        <p>所有官方扩展均运行于权限受控的 Goja JS 沙箱，保持核心极致轻盈，按需一键安装。</p>
      </div>
    </div>

    <div class="store-grid">
      <div v-for="app in storeApps" :key="app.id" class="card store-card">
        <div class="card-body" style="display:flex;flex-direction:column;justify-content:space-between;gap:14px;height:100%">
          <div>
            <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;margin-bottom:8px">
              <strong style="font-size:15.5px;display:flex;align-items:flex-start;gap:7px;line-height:1.35"><Store :size="16" style="color:var(--brand);flex-shrink:0;margin-top:3px" /> <span>{{ app.name }}</span></strong>
              <span class="tag" :class="app.installed ? 'green' : 'blue'">{{ app.installed ? '已安装' : '官方' }} v{{ app.version }}</span>
            </div>
            <p style="margin:0 0 10px;font-size:13px;color:var(--text-secondary);line-height:1.55">{{ app.description }}</p>
            <div class="ops">
              <code v-for="tag in app.tags" :key="tag">{{ tag }}</code>
            </div>
            <div v-if="app.installed && app.id === 'tvbox-source'" style="margin-top:12px;display:flex;flex-direction:column;gap:6px">
              <div class="batch-bar" style="margin:0;font-size:12px">
                <span style="flex:1;overflow:hidden;text-overflow:ellipsis">TVBox / 单线路配置：<code>{{ originURL }}/ext/tvbox-source/config.json</code></span>
                <button type="button" class="btn primary xs" @click="copyText(originURL + '/ext/tvbox-source/config.json')"><Copy :size="11" /> 复制</button>
              </div>
              <div class="batch-bar" style="margin:0;font-size:12px">
                <span style="flex:1;overflow:hidden;text-overflow:ellipsis">影视仓多仓地址：<code>{{ originURL }}/ext/tvbox-source/depot.json</code></span>
                <button type="button" class="btn secondary xs" @click="copyText(originURL + '/ext/tvbox-source/depot.json')"><Copy :size="11" /> 复制</button>
              </div>
              <div class="batch-bar" style="margin:0;font-size:12px">
                <span style="flex:1;overflow:hidden;text-overflow:ellipsis">MacCMS 采集源：<code>{{ originURL }}/ext/tvbox-source/vod</code></span>
                <button type="button" class="btn secondary xs" @click="copyText(originURL + '/ext/tvbox-source/vod')"><Copy :size="11" /> 复制</button>
              </div>
            </div>
          </div>
          <div class="ops">
            <button v-if="!app.installed" type="button" class="btn primary sm" @click="installApp(app)">一键安装并启用</button>
            <template v-else>
              <button v-if="app.id === 'maccms-v10-migrator'" type="button" class="btn primary sm" @click="showMigrator = true">打开迁移向导</button>
              <button type="button" class="btn secondary sm" @click="navigate('plugins')">前往配置</button>
              <button type="button" class="btn danger sm" @click="uninstallPlugin(app.id)">卸载</button>
            </template>
          </div>
        </div>
      </div>
    </div>

    <BaseDrawer
      :open="showMigrator"
      title="苹果CMS v10 一键无损迁移向导"
      subtitle="直连旧站 MySQL 或导入离线 JSON 快照，自动将 $$$/#/$ 拆分为规范化剧集表"
      size="lg"
      @close="showMigrator = false"
    >
      <div class="form-grid">
        <label class="field">苹果CMS MySQL DSN（直连 MySQL 时填写）
          <input v-model="migratorForm.mysql_dsn" placeholder="user:pass@tcp(127.0.0.1:3306)/maccms?charset=utf8mb4" />
        </label>
        <label class="field">数据表前缀 <input v-model="migratorForm.table_prefix" placeholder="mac_" /></label>
      </div>
      <label class="field" style="margin-top:12px">或粘贴离线 JSON 导出包 (snapshot_json)
        <textarea v-model="migratorForm.snapshot_json" rows="6" style="font-family:var(--font-mono)" />
      </label>
      <div class="switch-grid" style="margin-top:14px">
        <BaseSwitch v-model="migratorForm.dry_run" label="演练模式 Dry-Run（仅预览统计，不写库）" />
        <BaseSwitch v-model="migratorForm.migrate_users" label="同步迁移旧站会员与积分" />
      </div>
      <div v-if="migratorResult" class="batch-bar" style="margin-top:14px;margin-bottom:0">
        模式：{{ migratorResult.mode }} ({{ migratorResult.dry_run ? '演练' : '正式写入' }}) ·
        分类 +{{ migratorResult.categories_imported }} · 新增影片 {{ migratorResult.videos_created }} · 剧集 {{ migratorResult.episodes_imported }}
      </div>
      <template #footer>
        <button type="button" class="btn secondary" @click="showMigrator = false">关闭</button>
        <button type="button" class="btn primary" @click="runMigrator">{{ migratorForm.dry_run ? '执行演练预览' : '开始正式迁移' }}</button>
      </template>
    </BaseDrawer>
  </section>

  <!-- 2. Goja Plugins Sandbox -->
  <section v-else-if="activeTab === 'plugins'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>Goja JS 安全插件沙箱</h1>
        <p>插件隔离执行、超时熔断与出站 HTTP 域名白名单审计，杜绝传统 PHP Webshell 隐患。</p>
      </div>
      <label class="btn primary" style="cursor:pointer">
        <Upload :size="14" /> 上传插件 .zip 包
        <input type="file" accept=".zip" style="display:none" @change="uploadPluginZip" />
      </label>
    </div>

    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th>插件 ID</th><th>名称与版本</th><th>启用</th><th>监听 Hooks</th><th>HTTP 白名单</th><th style="width:165px">操作</th></tr></thead>
        <tbody>
          <tr v-for="p in pluginStates" :key="p.manifest.id">
            <td><code>{{ p.manifest.id }}</code></td>
            <td><strong>{{ p.manifest.name }}</strong> <span class="tag">v{{ p.manifest.version }}</span></td>
            <td><BaseSwitch :model-value="p.is_enabled" size="sm" @update:model-value="(val) => togglePlugin(p, val)" /></td>
            <td><code>{{ (p.manifest.hooks ?? []).join(', ') || '-' }}</code></td>
            <td><code>{{ (p.manifest.permissions?.http_allowlist ?? []).join(', ') || '禁止外网' }}</code></td>
            <td>
              <div class="ops">
                <button type="button" class="btn soft sm" @click="openPluginConfig(p)"><Settings :size="12" /> 配置</button>
                <button type="button" class="btn danger sm icon-only" @click="uninstallPlugin(p.manifest.id)"><Trash2 :size="12" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!pluginStates.length"><td colspan="6" class="empty-cell">plugins/ 目录暂无插件</td></tr>
        </tbody>
      </table>
    </div>

    <BaseDrawer
      :open="!!configPlugin"
      :title="`插件参数配置 — ${configPlugin?.manifest.name || ''}`"
      subtitle="JSON 格式配置，保存后立即热重载至 Goja 沙箱"
      size="md"
      @close="configPlugin = null"
    >
      <textarea v-model="pluginConfigText" rows="14" style="font-family:var(--font-mono)" />
      <template #footer>
        <button type="button" class="btn secondary" @click="configPlugin = null">取消</button>
        <button type="button" class="btn primary" @click="savePluginConfig">保存并热重载</button>
      </template>
    </BaseDrawer>
  </section>

  <!-- 3. Themes -->
  <section v-else-if="activeTab === 'themes'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>主题市场热安装与可视化外观配置</h1>
        <p>上传 Pongo2 主题 .zip 包不停机热切换，基于 theme.json 动态生成参数表单。</p>
      </div>
      <label class="btn primary" style="cursor:pointer">
        <Upload :size="14" /> 上传主题 .zip 包
        <input type="file" accept=".zip" style="display:none" @change="uploadThemeZip" />
      </label>
    </div>

    <div class="kpi-grid" style="grid-template-columns:repeat(auto-fill, minmax(260px, 1fr))">
      <div v-for="t in availableThemes" :key="t.id" class="card">
        <div class="card-body">
          <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:6px">
            <strong>{{ t.name }}</strong>
            <span class="tag blue">v{{ t.version }}</span>
          </div>
          <p style="margin:0 0 12px;font-size:12.5px;color:var(--text-muted)">引擎：{{ t.engine }} · 作者：{{ t.author }}</p>
          <div class="ops">
            <button v-if="activeTheme?.id === t.id" type="button" class="btn secondary sm" disabled>
              <CheckCircle2 :size="13" /> 当前已启用
            </button>
            <button v-else type="button" class="btn primary sm" @click="activateTheme(t.id)">热切换启用</button>
            <button v-if="isSuperAdmin" type="button" class="btn soft sm" @click="openThemeEditor(t)">
              <Code2 :size="13" /> 在线编辑模板
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- V2.0 Online Theme Template File Editor Drawer -->
    <BaseDrawer
      :open="!!editorTheme"
      :title="`在线模板文件编辑器 — ${editorTheme?.name || ''}`"
      subtitle="直接在线修改 Pongo2 HTML / CSS / JS 模板文件，保存后零重启即时热重载（支持 Ctrl+S）"
      size="xl"
      @close="editorTheme = null"
    >
      <div class="tpl-editor-grid">
        <aside class="tpl-file-tree">
          <div class="tpl-tree-head">模板目录 ({{ editorFiles.length }})</div>
          <button
            v-for="f in editorFiles"
            :key="f.path"
            type="button"
            class="tpl-file-item"
            :class="{ active: editorCurrentPath === f.path }"
            @click="selectThemeFile(f.path)"
          >
            <FileCode :size="13" />
            <span class="tpl-file-path">{{ f.path }}</span>
          </button>
        </aside>
        <div class="tpl-code-pane">
          <div class="tpl-code-bar">
            <code>themes/{{ editorTheme?.id }}/{{ editorCurrentPath || '...' }}</code>
            <span style="font-size:11.5px;color:var(--text-muted)">{{ editorLoading ? '读取中...' : `${editorContent.length} 字符 · 按 Ctrl+S 快速保存` }}</span>
          </div>
          <textarea
            v-model="editorContent"
            class="tpl-textarea"
            spellcheck="false"
            :disabled="editorLoading || !editorCurrentPath"
            @keydown="handleEditorKeydown"
          />
        </div>
      </div>
      <template #footer>
        <button type="button" class="btn secondary" @click="editorTheme = null">关闭</button>
        <button type="button" class="btn primary" :disabled="editorSaving || !editorCurrentPath" @click="saveThemeFile">
          <Save :size="14" /> {{ editorSaving ? '保存热重载中...' : '保存并热重载模板' }}
        </button>
      </template>
    </BaseDrawer>

    <div v-if="activeTheme?.settings_schema?.length" class="card">
      <div class="card-header">
        <h3 class="card-title">当前主题可视化参数（{{ activeTheme.name }}）</h3>
        <button type="button" class="btn primary sm" @click="saveThemeConfig"><Save :size="13" /> 保存并立即生效</button>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <label v-for="field in activeTheme.settings_schema" :key="field.key" class="field">
            {{ field.label }}
            <input v-if="field.type === 'color'" v-model="themeForm[field.key]" type="color" style="height:38px;padding:2px" />
            <input v-else-if="field.type === 'number'" v-model.number="themeForm[field.key]" type="number" />
            <textarea v-else-if="field.type === 'textarea'" v-model="themeForm[field.key] as string" rows="3" />
            <input v-else v-model="themeForm[field.key]" type="text" />
          </label>
        </div>
      </div>
    </div>
  </section>

  <!-- 4. Security 2FA & Audit Logs -->
  <section v-else-if="activeTab === 'security'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>安全加固（密码 / 2FA）与管理员审计日志</h1>
        <p>强制高强度密码策略、RFC 6238 TOTP 双因素认证与全链路敏感操作追溯。</p>
      </div>
    </div>

    <div class="form-grid" style="margin-bottom:18px">
      <div class="card">
        <div class="card-header"><h3 class="card-title"><KeyRound :size="15" /> 修改管理员密码</h3></div>
        <form class="card-body" style="display:flex;flex-direction:column;gap:12px" @submit.prevent="changePassword">
          <label class="field">当前原密码 <input v-model="pwdForm.old_password" type="password" required /></label>
          <label class="field">新密码（至少 8 位） <input v-model="pwdForm.new_password" type="password" required minlength="8" /></label>
          <div><button type="submit" class="btn primary">更新登录密码</button></div>
        </form>
      </div>

      <div v-if="isSuperAdmin" class="card">
        <div class="card-header">
          <h3 class="card-title"><Shield :size="15" /> TOTP 双因素认证 (2FA)</h3>
          <span v-if="totpInfo" class="tag" :class="totpInfo.enabled ? 'green' : 'amber'">{{ totpInfo.enabled ? '已开启保护' : '未开启' }}</span>
        </div>
        <div v-if="totpInfo" class="card-body" style="display:flex;flex-direction:column;gap:10px;font-size:13px">
          <div>密钥 Secret：<code>{{ totpInfo.secret }}</code></div>
          <div style="word-break:break-all;font-size:12px;color:var(--text-muted)">OTPAuth URI：<code>{{ totpInfo.otpauth_uri }}</code></div>
          <div class="inline-row" style="margin-top:4px">
            <input v-model="totpVerifyCode" placeholder="输入验证器 6 位动态码" maxlength="6" style="flex:1" />
            <button v-if="!totpInfo.enabled" type="button" class="btn primary" @click="enable2FA">验证并开启</button>
            <button v-else type="button" class="btn danger" @click="disable2FA">验证并关闭</button>
          </div>
        </div>
      </div>
    </div>

    <!-- V1.6: Multi-Admin Accounts & RBAC Role Assignment (super_admin only) -->
    <div v-if="isSuperAdmin" class="card" style="margin-bottom:18px">
      <div class="card-header">
        <h3 class="card-title"><UserCog :size="15" /> 多管理员账号与 RBAC 角色授权</h3>
        <span style="font-size:12px;color:var(--text-muted)"><code>super_admin</code> 全权限 · <code>editor</code> 内容/采集/审核权限（屏蔽备份、密钥、财务核销与 2FA）</span>
      </div>
      <div class="card-body">
        <form class="toolbar" style="margin-bottom:14px" @submit.prevent="createAdminAcc">
          <div class="toolbar-group" style="flex:1">
            <input v-model="newAdminForm.username" placeholder="新管理员账号" required style="width:140px" />
            <input v-model="newAdminForm.nickname" placeholder="显示昵称" style="width:130px" />
            <input v-model="newAdminForm.password" type="password" placeholder="初始密码（至少8位）" required minlength="8" style="width:170px" />
            <select v-model="newAdminForm.role" style="width:150px">
              <option value="editor">内容编辑 (editor)</option>
              <option value="super_admin">超级管理员 (super_admin)</option>
            </select>
          </div>
          <button type="submit" class="btn primary sm"><Plus :size="14" /> 添加管理员</button>
        </form>
        <div style="overflow-x:auto">
          <table class="data-table">
            <thead><tr><th>ID</th><th>账号</th><th>昵称 / 邮箱</th><th>当前角色</th><th style="width:200px">调整角色</th></tr></thead>
            <tbody>
              <tr v-for="adm in adminAccounts" :key="adm.id">
                <td><code>#{{ adm.id }}</code></td>
                <td><strong>{{ adm.username }}</strong> <span v-if="adm.id === currentUser?.id" class="tag blue">当前账号</span></td>
                <td>{{ adm.nickname }} · {{ adm.email }}</td>
                <td><span class="tag" :class="adm.role === 'super_admin' ? 'red' : 'purple'">{{ adm.role === 'super_admin' ? '超级管理员' : '内容编辑' }}</span></td>
                <td>
                  <select
                    :value="adm.role"
                    :disabled="adm.id === currentUser?.id"
                    style="width:170px"
                    @change="changeAdminRole(adm.id, ($event.target as HTMLSelectElement).value)"
                  >
                    <option value="super_admin">超级管理员 (super_admin)</option>
                    <option value="editor">内容编辑 (editor)</option>
                    <option value="member">降级为普通会员</option>
                  </select>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <div v-if="isSuperAdmin" class="card">
      <div class="card-header"><h3 class="card-title">管理员关键操作审计日志</h3></div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>ID</th><th>操作人</th><th>动作</th><th>目标</th><th>详情</th><th>IP</th><th>时间</th></tr></thead>
          <tbody>
            <tr v-for="a in auditLogs" :key="a.id">
              <td><code>#{{ a.id }}</code></td>
              <td><strong>{{ a.username }}</strong></td>
              <td><code>{{ a.action }}</code></td>
              <td>{{ a.target }}</td>
              <td class="mono-truncate">{{ a.detail || '-' }}</td>
              <td class="num">{{ a.ip }}</td>
              <td>{{ new Date(a.created_at).toLocaleString() }}</td>
            </tr>
            <tr v-if="!auditLogs.length"><td colspan="7" class="empty-cell">暂无审计记录</td></tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>

<style scoped>
.store-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
  gap: 16px;
}
.tpl-editor-grid {
  display: grid;
  grid-template-columns: 230px 1fr;
  gap: 14px;
  min-height: 520px;
}
.tpl-file-tree {
  border: 1px solid var(--border-color);
  border-radius: 10px;
  background: var(--bg-subtle);
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 560px;
  overflow-y: auto;
}
.tpl-tree-head {
  font-size: 11.5px;
  font-weight: 700;
  color: var(--text-muted);
  padding: 4px 8px 6px;
  border-bottom: 1px solid var(--border-subtle);
  margin-bottom: 4px;
}
.tpl-file-item {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 7px 9px;
  border-radius: 7px;
  border: none;
  background: transparent;
  color: var(--text-secondary);
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
}
.tpl-file-item:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.tpl-file-item.active {
  background: var(--brand-soft);
  color: var(--brand);
  font-weight: 600;
}
.tpl-file-path {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tpl-code-pane {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.tpl-code-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 7px 11px;
  border-radius: 8px;
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
  font-size: 12px;
}
.tpl-textarea {
  flex: 1;
  min-height: 490px;
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.6;
  resize: vertical;
  tab-size: 2;
}
@media (max-width: 780px) {
  .tpl-editor-grid { grid-template-columns: 1fr; }
}
</style>
