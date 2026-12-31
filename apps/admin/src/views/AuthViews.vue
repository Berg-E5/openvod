<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import { CheckCircle2, Database, KeyRound, Lock, Shield, Sparkles, User } from 'lucide-vue-next';
import { adminApi, setToken } from '../api/client';
import {
  connectTranscodeSSE,
  currentUser,
  refreshAll,
  setupStatus,
  toastError,
  toastSuccess,
} from '../stores/adminStore';
import ToastStack from '../components/ui/ToastStack.vue';

const loading = ref(false);
const loginForm = reactive({ identifier: 'admin', password: '', totp_code: '' });
const setupForm = reactive({
  site_name: 'OpenVOD 影院',
  admin_username: 'admin',
  admin_email: 'admin@openvod.local',
  admin_password: '',
  admin_path: setupStatus.value.admin_path || '',
  db_driver: setupStatus.value.db_driver || 'sqlite',
  db_dsn: './data/openvod.db',
});

watch(
  () => setupStatus.value,
  (st) => {
    if (!setupForm.admin_path && st.admin_path) setupForm.admin_path = st.admin_path;
    if (st.db_driver) setupForm.db_driver = st.db_driver;
  },
  { immediate: true, deep: true },
);

async function handleSetupTestDB() {
  try {
    await adminApi.testDB(setupForm.db_driver, setupForm.db_dsn);
    toastSuccess('数据库连接测试成功！');
  } catch (err) {
    toastError(err);
  }
}

async function handleInstall() {
  loading.value = true;
  try {
    const res = await adminApi.install({ ...setupForm });
    setupStatus.value = res;
    toastSuccess(`初始化完成！隐藏后台路径：${res.admin_path}，请使用新账号登录`);
  } catch (err) {
    toastError(err);
  } finally {
    loading.value = false;
  }
}

async function handleLogin() {
  loading.value = true;
  try {
    const res = await adminApi.login(loginForm.identifier, loginForm.password, loginForm.totp_code);
    if (res.user.role !== 'super_admin' && res.user.role !== 'editor') {
      setToken('');
      currentUser.value = null;
      toastError(new Error('该账号为普通会员账号，请前往网站前台登录；管理后台仅限管理员账号访问'));
      return;
    }
    setToken(res.access_token);
    currentUser.value = res.user;
    await refreshAll();
    void connectTranscodeSSE();
    toastSuccess(`欢迎回来，${res.user.nickname || res.user.username}`);
  } catch (err) {
    toastError(err);
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <div class="auth-page">
    <!-- Setup Wizard -->
    <div v-if="!setupStatus.installed" class="setup-shell card">
      <div class="setup-head">
        <div class="brand-badge">
          <Sparkles :size="18" />
          <span>OpenVOD CMS 安装向导</span>
        </div>
        <h1>2 分钟完成站点初始化</h1>
        <p>自动初始化 39 张规范化数据表、安全随机后台路径与超级管理员账号。</p>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <label class="field">站点名称 <input v-model="setupForm.site_name" /></label>
          <label class="field">隐藏后台路径（默认沿用当前配置，留空自动随机生成） <input v-model="setupForm.admin_path" placeholder="/panel-xxxx" /></label>
          <label class="field">管理员账号 <input v-model="setupForm.admin_username" /></label>
          <label class="field">管理员密码（至少 6 位） <input v-model="setupForm.admin_password" type="password" /></label>
          <label class="field">数据库驱动
            <select v-model="setupForm.db_driver">
              <option value="postgres">PostgreSQL 16 (生产推荐)</option>
              <option value="mysql">MySQL 8.0</option>
              <option value="sqlite">SQLite 3 (单机零依赖)</option>
            </select>
          </label>
          <label class="field">数据库连接串 (DSN) <input v-model="setupForm.db_dsn" /></label>
        </div>
        <div class="ops" style="justify-content:flex-end;margin-top:20px">
          <button type="button" class="btn secondary" @click="handleSetupTestDB">
            <Database :size="15" /> 测试数据库连接
          </button>
          <button type="button" class="btn primary" :disabled="loading" @click="handleInstall">
            {{ loading ? '初始化中...' : '立即完成安装' }}
          </button>
        </div>
      </div>
    </div>

    <!-- Split-Screen Light Enterprise Login -->
    <div v-else class="login-split card">
      <section class="login-brand-side">
        <div class="brand-row">
          <span class="brand-square">
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none">
              <rect x="2" y="2" width="20" height="20" rx="6" fill="#2563EB" />
              <path d="M9.5 8.2L16.5 12L9.5 15.8V8.2Z" fill="#ffffff" />
            </svg>
          </span>
          <div>
            <strong>OpenVOD CMS</strong>
            <span class="tag blue" style="margin-left:8px">v2.2</span>
          </div>
        </div>
        <h2>现代化开源影视内容管理控制台</h2>
        <p class="brand-desc">面向专业站长与开发者的 Go + Vue 3 工业级中后台，把复杂留给系统，把简单留给站长。</p>
        <ul class="feature-list">
          <li><CheckCircle2 :size="16" /> 智能线路测速优选与一键美化：告别 rym3u8 原始代号，自动按延迟置顶最快 HLS 线路</li>
          <li><CheckCircle2 :size="16" /> 自适应精简 / 完整工作区 + 3 步开站引导与智能健康诊断，零门槛高效上手</li>
          <li><CheckCircle2 :size="16" /> 采集中心一体化、双模剧集编辑器、回收站、全库数据替换急救箱与跨主题全局设置</li>
          <li><CheckCircle2 :size="16" /> 5 套官方主题零重启切换 + 模板在线编辑，支持游客继续观看、关灯影院与断线无感切源</li>
        </ul>
      </section>

      <form class="login-form-side" @submit.prevent="handleLogin">
        <h1>登录控制台</h1>
        <p class="login-hint">本地开发默认账号：<code>admin</code> / <code>openvod123</code></p>

        <label class="field">
          <span>用户名或邮箱</span>
          <div class="input-icon-wrap">
            <User :size="15" class="in-icon" />
            <input v-model="loginForm.identifier" required autocomplete="username" placeholder="请输入管理员账号" />
          </div>
        </label>

        <label class="field">
          <span>登录密码</span>
          <div class="input-icon-wrap">
            <Lock :size="15" class="in-icon" />
            <input v-model="loginForm.password" type="password" required autocomplete="current-password" placeholder="请输入登录密码" />
          </div>
        </label>

        <label class="field">
          <span>2FA 双因素动态码（未开启留空）</span>
          <div class="input-icon-wrap">
            <KeyRound :size="15" class="in-icon" />
            <input v-model="loginForm.totp_code" placeholder="6 位 TOTP 验证码" maxlength="6" />
          </div>
        </label>

        <button class="btn primary full" type="submit" :disabled="loading" style="margin-top:6px">
          <Shield :size="15" />
          <span>{{ loading ? '安全校验中...' : '登录管理控制台' }}</span>
        </button>
      </form>
    </div>

    <ToastStack />
  </div>
</template>

<style scoped>
.auth-page {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
  background:
    radial-gradient(circle at 12% 15%, rgba(37, 99, 235, 0.08), transparent 40%),
    radial-gradient(circle at 88% 85%, rgba(124, 58, 237, 0.06), transparent 40%),
    var(--bg-canvas);
}

.setup-shell {
  width: 100%;
  max-width: 700px;
  overflow: hidden;
}
.setup-head {
  padding: 24px 24px 16px;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
}
.setup-head h1 { margin: 10px 0 4px; font-size: 21px; }
.setup-head p { margin: 0; font-size: 13px; color: var(--text-muted); }
.brand-badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 999px;
  background: var(--brand-soft);
  color: var(--brand);
  font-size: 12px;
  font-weight: 600;
}

.login-split {
  width: 100%;
  max-width: 880px;
  display: grid;
  grid-template-columns: 1.08fr 1fr;
  overflow: hidden;
  box-shadow: var(--shadow-md);
}

.login-brand-side {
  padding: 38px 34px;
  background:
    linear-gradient(155deg, #eff6ff 0%, #f8fafc 55%, #f5f3ff 100%);
  border-right: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  justify-content: center;
}
[data-theme="dark"] .login-brand-side {
  background: linear-gradient(155deg, #162138 0%, #131926 100%);
}

.brand-row {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 22px;
  font-size: 18px;
}
.brand-square { display: grid; place-items: center; }
.login-brand-side h2 {
  margin: 0 0 10px;
  font-size: 22px;
  line-height: 1.35;
  color: var(--text-primary);
}
.brand-desc {
  margin: 0 0 22px;
  font-size: 13.5px;
  color: var(--text-secondary);
}
.feature-list {
  list-style: none;
  padding: 0;
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 11px;
  font-size: 13px;
  color: var(--text-secondary);
}
.feature-list li {
  display: flex;
  align-items: flex-start;
  gap: 9px;
}
.feature-list svg {
  color: var(--brand);
  flex-shrink: 0;
  margin-top: 2px;
}

.login-form-side {
  padding: 38px 34px;
  display: flex;
  flex-direction: column;
  gap: 15px;
  justify-content: center;
  background: var(--bg-surface);
}
.login-form-side h1 {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
}
.login-hint {
  margin: -8px 0 4px;
  font-size: 12.5px;
  color: var(--text-muted);
}

.input-icon-wrap {
  position: relative;
  display: flex;
  align-items: center;
}
.in-icon {
  position: absolute;
  left: 11px;
  color: var(--text-muted);
  pointer-events: none;
}
.input-icon-wrap input {
  padding-left: 34px !important;
}

@media (max-width: 780px) {
  .login-split { grid-template-columns: 1fr; max-width: 440px; }
  .login-brand-side { display: none; }
}
</style>
