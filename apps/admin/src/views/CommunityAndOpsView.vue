<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import {
  CheckCircle2,
  Database,
  Download,
  ExternalLink,
  Mail,
  Plus,
  RefreshCw,
  Save,
  Send,
  Trash2,
  Upload,
  Zap,
} from 'lucide-vue-next';
import { adminApi, type GovernanceConfig, type GuestbookItem } from '../api/client';
import {
  activeTab,
  comments,
  confirmAction,
  friendLinks,
  governance,
  guestbooks,
  isSuperAdmin,
  refreshAll,
  seoTemplates,
  setupStatus,
  sitePopup,
  smtpConfig,
  smtpHasPassword,
  toastError,
  toastSuccess,
  videoReports,
} from '../stores/adminStore';
import BaseSwitch from '../components/ui/BaseSwitch.vue';

// --- Feedback ---
const gbReplyMap = reactive<Record<number, string>>({});
async function markReport(id: number, status: string) {
  try {
    await adminApi.resolveReport(id, status, status === 'resolved' ? '已核实修复' : '已忽略');
    toastSuccess('报错工单已更新');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function replyGB(g: GuestbookItem, status: string) {
  try {
    const reply = (gbReplyMap[g.id] ?? g.admin_reply) || '已为您补齐片源，请前往站内搜索观看！';
    await adminApi.replyGuestbook(g.id, reply, status);
    toastSuccess('求片留言已回复');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function removeGB(id: number) {
  try {
    await adminApi.deleteGuestbook(id);
    toastSuccess('留言已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Comments ---
async function approveComment(id: number) {
  try {
    await adminApi.approveComment(id);
    toastSuccess('影评已审核通过并公开展示');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function removeComment(id: number) {
  try {
    await adminApi.deleteComment(id);
    toastSuccess('影评已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- SEO & Ops ---
async function saveSEO() {
  try {
    await adminApi.saveSEOTemplates({ ...seoTemplates });
    toastSuccess('动态 SEO 变量模板已热生效！');
  } catch (err) {
    toastError(err);
  }
}
async function flushHits() {
  try {
    const r = await adminApi.flushHitsBuffer();
    toastSuccess(`点击量缓冲已刷盘（同步 ${r.flushed_videos} 部影片并校验日/周/月榜）`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function reindexSearch() {
  try {
    const r = await adminApi.reindexSearch();
    toastSuccess(`全文索引重建完成，共索引 ${r.indexed} 部影片`);
  } catch (err) {
    toastError(err);
  }
}
async function purgeHotCache() {
  try {
    const r = await adminApi.purgeCache();
    toastSuccess(`全站热点页面与 ViewModel 缓存已即时失效 (Epoch: ${r.epoch})`);
  } catch (err) {
    toastError(err);
  }
}
async function exportBackup(format: 'json' | 'sqlite') {
  try {
    const name = await adminApi.downloadBackup(format);
    toastSuccess(`备份文件已开始下载：${name}`);
  } catch (err) {
    toastError(err);
  }
}

const restoreInput = ref<HTMLInputElement | null>(null);
const restoring = ref(false);
function triggerRestorePicker() {
  restoreInput.value?.click();
}
async function handleRestoreFile(ev: Event) {
  const input = ev.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  const ok = await confirmAction({
    title: '确认导入 JSON 备份恢复？',
    message: `即将导入备份包「${file.name}」，将按主键增量覆盖/合并分类、影片、剧集、专题、资讯与站点配置（不会覆盖密文密钥），确认继续吗？`,
    confirmText: '开始导入恢复',
  });
  if (!ok) return;
  restoring.value = true;
  try {
    const res = await adminApi.restoreBackup(file);
    const total = Object.values(res.restored || {}).reduce((a, b) => a + b, 0);
    toastSuccess(`JSON 备份导入成功（源版本 ${res.source_version || '-'}，共恢复/合并 ${total} 条记录）`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  } finally {
    restoring.value = false;
  }
}

// --- Operations: UGC Governance, Site Popup, Links, SMTP & Global Keys ---
const opsTab = ref<'gov' | 'popup' | 'links' | 'smtp' | 'keys'>('gov');
const testEmailTo = ref('');
const sendingTestMail = ref(false);

async function saveSMTP() {
  try {
    await adminApi.saveSMTP({ ...smtpConfig });
    smtpConfig.password = '';
    toastSuccess('SMTP 邮件服务器配置已保存生效！');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function sendTestMail() {
  if (!testEmailTo.value.trim()) {
    toastError('请先填写测试收件人邮箱');
    return;
  }
  sendingTestMail.value = true;
  try {
    await adminApi.testSMTP(testEmailTo.value.trim());
    toastSuccess(`测试邮件已成功发送至 ${testEmailTo.value.trim()}`);
  } catch (err) {
    toastError(err);
  } finally {
    sendingTestMail.value = false;
  }
}
const sensitiveWordsText = ref('');
watch(
  () => governance.sensitive_words,
  (list) => {
    sensitiveWordsText.value = (list ?? []).join(', ');
  },
  { immediate: true, deep: true },
);

async function saveGov() {
  try {
    const payload: GovernanceConfig = {
      ...governance,
      sensitive_words: sensitiveWordsText.value.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean),
    };
    await adminApi.saveGovernance(payload);
    toastSuccess('UGC 审核、敏感词库与站点安全治理配置已保存生效！');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function savePopup() {
  try {
    await adminApi.saveSitePopup({ ...sitePopup });
    toastSuccess('首页防失联弹窗公告已保存生效');
  } catch (err) {
    toastError(err);
  }
}

const linkForm = reactive({ name: '', url: '', sort_order: 10 });
async function addLink() {
  try {
    await adminApi.createLink({ ...linkForm, is_enabled: true });
    linkForm.name = '';
    linkForm.url = '';
    toastSuccess('友情链接已添加至全站页脚');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function removeLink(id: number) {
  try {
    await adminApi.deleteLink(id);
    toastSuccess('友链已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

const sysKeys = reactive({ tmdb_api_key: '', epay_api_url: '', epay_pid: '', epay_key: '', stripe_webhook_secret: '' });
async function saveKeys() {
  try {
    const jobs: Promise<unknown>[] = [];
    if (sysKeys.tmdb_api_key.trim()) jobs.push(adminApi.saveSetting('scraper', 'tmdb_api_key', sysKeys.tmdb_api_key.trim(), true));
    if (sysKeys.epay_api_url.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_api_url', sysKeys.epay_api_url.trim(), false));
    if (sysKeys.epay_pid.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_pid', sysKeys.epay_pid.trim(), false));
    if (sysKeys.epay_key.trim()) jobs.push(adminApi.saveSetting('payment', 'epay_key', sysKeys.epay_key.trim(), true));
    if (sysKeys.stripe_webhook_secret.trim()) jobs.push(adminApi.saveSetting('payment', 'stripe_webhook_secret', sysKeys.stripe_webhook_secret.trim(), true));
    await Promise.all(jobs);
    toastSuccess('全局外部服务密钥已持久化生效');
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <!-- 1. Feedback & Guestbook -->
  <section v-if="activeTab === 'feedback'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>播放报错工单与求片留言板</h1>
        <p>及时响应前台访客播放异常反馈，处理求片留言并一键回复“已补片”。</p>
      </div>
    </div>

    <div class="card" style="margin-bottom:18px">
      <div class="card-header"><h3 class="card-title">播放异常报错工单</h3></div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>ID</th><th>影片 / 剧集</th><th>线路</th><th>原因</th><th>补充详情</th><th>状态</th><th style="width:175px">操作</th></tr></thead>
          <tbody>
            <tr v-for="r in videoReports" :key="r.id">
              <td><code>#{{ r.id }}</code></td>
              <td><strong>{{ r.video_title || ('影片 #' + r.video_id) }}</strong> <small>(EP #{{ r.episode_id }})</small></td>
              <td><code>{{ r.source_code || '-' }}</code></td>
              <td><span class="tag amber">{{ r.reason }}</span></td>
              <td>{{ r.detail || '-' }}</td>
              <td><span class="tag" :class="r.status === 'resolved' ? 'green' : 'amber'">{{ r.status }}</span></td>
              <td>
                <div v-if="r.status === 'open'" class="ops">
                  <button type="button" class="btn primary sm" @click="markReport(r.id, 'resolved')">标记修复</button>
                  <button type="button" class="btn secondary sm" @click="markReport(r.id, 'ignored')">忽略</button>
                </div>
              </td>
            </tr>
            <tr v-if="!videoReports.length"><td colspan="7" class="empty-cell">暂无播放报错工单</td></tr>
          </tbody>
        </table>
      </div>
    </div>

    <div class="card">
      <div class="card-header"><h3 class="card-title">求片与建议留言板 (/gbook)</h3></div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>ID</th><th>昵称 / 分类</th><th>留言内容</th><th>站长回复</th><th>状态</th><th style="width:170px">操作</th></tr></thead>
          <tbody>
            <tr v-for="g in guestbooks" :key="g.id">
              <td><code>#{{ g.id }}</code></td>
              <td><strong>{{ g.author_name }}</strong><div><span class="tag blue">{{ g.category === 'request' ? '求片' : '建议' }}</span></div></td>
              <td>{{ g.content }}</td>
              <td><input v-model="gbReplyMap[g.id]" class="cell-input" :placeholder="g.admin_reply || '输入站长回复...'" /></td>
              <td><span class="tag" :class="g.status === 'fulfilled' ? 'green' : 'amber'">{{ g.status }}</span></td>
              <td>
                <div class="ops">
                  <button type="button" class="btn primary sm" @click="replyGB(g, 'fulfilled')">已补片</button>
                  <button type="button" class="btn danger sm icon-only" @click="removeGB(g.id)"><Trash2 :size="12" /></button>
                </div>
              </td>
            </tr>
            <tr v-if="!guestbooks.length"><td colspan="6" class="empty-cell">暂无求片留言</td></tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>

  <!-- 2. Comments Moderation -->
  <section v-else-if="activeTab === 'comments'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>影评与讨论审核</h1>
        <p>开启“先审后发”后，新发表的影评将进入待审核队列，审核通过后前台立即展示。</p>
      </div>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th>ID</th><th>关联影片</th><th>昵称</th><th>评分</th><th>审核状态</th><th>影评内容</th><th style="width:170px">操作</th></tr></thead>
        <tbody>
          <tr v-for="c in comments" :key="c.id">
            <td><code>#{{ c.id }}</code></td>
            <td>{{ c.video_id ? '影片 #' + c.video_id : '站点留言' }}</td>
            <td><strong>{{ c.author_name }}</strong></td>
            <td class="num">{{ c.rating ? c.rating + ' 分' : '-' }}</td>
            <td><span class="tag" :class="c.status === 1 ? 'green' : 'amber'">{{ c.status === 1 ? '已发布' : '待审核' }}</span></td>
            <td>{{ c.content }}</td>
            <td>
              <div class="ops">
                <button v-if="c.status === 0" type="button" class="btn primary sm" @click="approveComment(c.id)">
                  <CheckCircle2 :size="12" /> 审核通过
                </button>
                <button type="button" class="btn danger sm icon-only" @click="removeComment(c.id)"><Trash2 :size="12" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!comments.length"><td colspan="7" class="empty-cell">暂无影评记录</td></tr>
        </tbody>
      </table>
    </div>
  </section>

  <!-- 3. SEO Templates & Ops Toolbox -->
  <section v-else-if="activeTab === 'seo_ops'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>动态 SEO 变量模板引擎与运维工具箱</h1>
        <p>可视化定制全站页面 SEO 元信息，一键刷盘热度缓冲与重建检索索引。</p>
      </div>
      <button type="button" class="btn primary" @click="saveSEO"><Save :size="14" /> 保存并热生效</button>
    </div>

    <div class="toolbar">
      <div class="toolbar-group">
        <button type="button" class="btn soft" @click="flushHits"><Zap :size="14" /> 立即刷盘点击量</button>
        <button type="button" class="btn secondary" @click="purgeHotCache"><RefreshCw :size="14" /> 清理全站热点缓存</button>
        <button type="button" class="btn secondary" @click="reindexSearch"><RefreshCw :size="14" /> 重建检索索引</button>
        <button v-if="isSuperAdmin" type="button" class="btn secondary" @click="exportBackup('json')"><Download :size="14" /> 导出 JSON 备份</button>
        <button v-if="isSuperAdmin" type="button" class="btn secondary" :disabled="restoring" @click="triggerRestorePicker"><Upload :size="14" /> {{ restoring ? '恢复中...' : '导入 JSON 恢复' }}</button>
        <input ref="restoreInput" type="file" accept=".json,application/json" style="display:none" @change="handleRestoreFile" />
        <button v-if="isSuperAdmin && setupStatus.db_driver === 'sqlite'" type="button" class="btn secondary" @click="exportBackup('sqlite')"><Database :size="14" /> 导出 SQLite 快照</button>
      </div>
      <div class="toolbar-group">
        <a href="/metrics" target="_blank" class="btn secondary sm">Prometheus /metrics <ExternalLink :size="12" /></a>
        <a href="/manifest.json" target="_blank" class="btn secondary sm">PWA Manifest <ExternalLink :size="12" /></a>
        <a href="/sitemap.xml" target="_blank" class="btn secondary sm">Sitemap <ExternalLink :size="12" /></a>
        <a href="/robots.txt" target="_blank" class="btn secondary sm">robots.txt <ExternalLink :size="12" /></a>
      </div>
    </div>

    <div class="card">
      <div class="card-header">
        <h3 class="card-title">页面 SEO 变量模板</h3>
        <span style="font-size:12px;color:var(--text-muted)">支持 <code>{site_name}</code> <code>{title}</code> <code>{remarks}</code> <code>{year}</code> <code>{region}</code> <code>{category}</code> <code>{actors}</code> <code>{episode}</code></span>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <label class="field">首页 Title <input v-model="seoTemplates.home_title" /></label>
          <label class="field">首页 Keywords <input v-model="seoTemplates.home_keywords" /></label>
          <label class="field">首页 Description <input v-model="seoTemplates.home_description" /></label>
          <label class="field">分类片库 Title <input v-model="seoTemplates.category_title" /></label>
          <label class="field">影片详情 Title <input v-model="seoTemplates.detail_title" /></label>
          <label class="field">影片详情 Keywords <input v-model="seoTemplates.detail_keywords" /></label>
          <label class="field">影片详情 Description <input v-model="seoTemplates.detail_description" /></label>
          <label class="field">播放页 Title <input v-model="seoTemplates.play_title" /></label>
          <label class="field">资讯页 Title <input v-model="seoTemplates.news_title" /></label>
          <label class="field">明星页 Title <input v-model="seoTemplates.actor_title" /></label>
        </div>
      </div>
    </div>
  </section>

  <!-- 4. Operations: UGC Governance, Popup, Links & Keys -->
  <section v-else-if="activeTab === 'operations'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>UGC 审核治理与站长运营中心</h1>
        <p>集中管理评论/求片审核、敏感词自动打码、全站维护开关、防失联弹窗、友链与全局密钥。</p>
      </div>
      <div class="seg-tabs" style="margin:0">
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'gov' }" @click="opsTab = 'gov'">UGC 与安全治理</button>
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'popup' }" @click="opsTab = 'popup'">防失联弹窗</button>
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'links' }" @click="opsTab = 'links'">友情链接</button>
        <button v-if="isSuperAdmin" type="button" class="seg-tab" :class="{ active: opsTab === 'smtp' }" @click="opsTab = 'smtp'">SMTP 邮件</button>
        <button type="button" class="seg-tab" :class="{ active: opsTab === 'keys' }" @click="opsTab = 'keys'">全局服务密钥</button>
      </div>
    </div>

    <div v-if="opsTab === 'gov'" class="card">
      <div class="card-header">
        <h3 class="card-title">UGC 审核开关、敏感词库与站点维护模式</h3>
        <button type="button" class="btn primary sm" @click="saveGov"><Save :size="13" /> 保存治理配置</button>
      </div>
      <div class="card-body">
        <div class="switch-grid" style="margin-bottom:18px">
          <BaseSwitch v-model="governance.comment_enabled" label="开启全站影评与弹幕" />
          <BaseSwitch v-model="governance.comment_audit" label="影评先审后发（新评论待审）" />
          <BaseSwitch v-model="governance.comment_require_login" label="评论/弹幕需登录会员" />
          <BaseSwitch v-model="governance.gbook_enabled" label="开启求片留言板" />
          <BaseSwitch v-model="governance.gbook_require_login" label="求片留言需登录" />
          <BaseSwitch v-model="governance.allow_register" label="开放新会员注册" />
          <BaseSwitch v-model="governance.maintenance_mode" label="全站维护模式（前台返回 503）" />
        </div>
        <div class="form-grid">
          <label class="field">全局敏感词库（逗号分隔，自动替换为 ***）
            <input v-model="sensitiveWordsText" placeholder="如：赌博, 违禁词, 推广域名" />
          </label>
          <label class="field">全站维护模式公告文案
            <input v-model="governance.maintenance_notice" />
          </label>
        </div>
      </div>
    </div>

    <div v-else-if="opsTab === 'popup'" class="card">
      <div class="card-header">
        <h3 class="card-title">首页防失联弹窗公告</h3>
        <div class="ops">
          <BaseSwitch v-model="sitePopup.enabled" label="启用弹窗" size="sm" />
          <button type="button" class="btn primary sm" @click="savePopup"><Save :size="13" /> 保存公告</button>
        </div>
      </div>
      <div class="card-body">
        <div class="form-grid cols-3" style="margin-bottom:12px">
          <label class="field">弹窗标题 <input v-model="sitePopup.title" /></label>
          <label class="field">按钮文案 <input v-model="sitePopup.button_text" /></label>
          <label class="field">版本号（变更版本号向所有访客重新弹出） <input v-model="sitePopup.version" /></label>
        </div>
        <label class="field">公告内容（支持 HTML，可放永久回家页 / Telegram 群通知）
          <textarea v-model="sitePopup.content_html" rows="5" />
        </label>
      </div>
    </div>

    <div v-else-if="opsTab === 'links'">
      <form class="toolbar" @submit.prevent="addLink">
        <div class="toolbar-group" style="flex:1">
          <input v-model="linkForm.name" placeholder="友链站点名称" required style="width:180px" />
          <input v-model="linkForm.url" placeholder="https://example.com" required style="flex:1" />
          <input v-model.number="linkForm.sort_order" type="number" placeholder="排序" style="width:90px" />
        </div>
        <button type="submit" class="btn primary"><Plus :size="15" /> 添加友链</button>
      </form>
      <div class="table-wrap">
        <table class="data-table">
          <thead><tr><th>ID</th><th>名称</th><th>链接地址</th><th>排序</th><th style="width:80px">操作</th></tr></thead>
          <tbody>
            <tr v-for="fl in friendLinks" :key="fl.id">
              <td><code>#{{ fl.id }}</code></td>
              <td><strong>{{ fl.name }}</strong></td>
              <td class="mono-truncate">{{ fl.url }}</td>
              <td class="num">{{ fl.sort_order }}</td>
              <td><button type="button" class="btn danger sm icon-only" @click="removeLink(fl.id)"><Trash2 :size="12" /></button></td>
            </tr>
            <tr v-if="!friendLinks.length"><td colspan="5" class="empty-cell">暂无友情链接</td></tr>
          </tbody>
        </table>
      </div>
    </div>

    <div v-else-if="opsTab === 'smtp'" class="card">
      <div class="card-header">
        <h3 class="card-title"><Mail :size="15" /> SMTP 邮件发信服务（注册验证与邮箱找回密码）</h3>
        <button type="button" class="btn primary sm" @click="saveSMTP"><Save :size="13" /> 保存 SMTP 配置</button>
      </div>
      <div class="card-body">
        <div class="switch-grid" style="margin-bottom:16px">
          <BaseSwitch v-model="smtpConfig.enabled" label="启用 SMTP 邮件服务" />
          <BaseSwitch v-model="smtpConfig.use_tls" label="使用 SSL/TLS 加密连接（465 端口推荐）" />
          <BaseSwitch v-model="smtpConfig.require_verify_on_register" label="新会员注册强制邮箱验证码校验" />
        </div>
        <div class="form-grid" style="margin-bottom:18px">
          <label class="field">SMTP 服务器地址 <input v-model="smtpConfig.host" placeholder="如 smtp.qq.com / smtp.gmail.com / smtp.resend.com" /></label>
          <label class="field">SMTP 端口 <input v-model.number="smtpConfig.port" type="number" placeholder="465 或 587" /></label>
          <label class="field">发信账号 (Username) <input v-model="smtpConfig.username" placeholder="noreply@example.com" /></label>
          <label class="field">
            授权码 / 密码 {{ smtpHasPassword ? '（已配置，留空保持不变）' : '' }}
            <input v-model="smtpConfig.password" type="password" :placeholder="smtpHasPassword ? '••••••••（留空不修改）' : '输入 SMTP 密码或授权码'" />
          </label>
          <label class="field">发件人显示名 <input v-model="smtpConfig.from_name" placeholder="OpenVOD 影院" /></label>
          <label class="field">发件邮箱地址 <input v-model="smtpConfig.from_email" placeholder="留空默认使用发信账号" /></label>
        </div>
        <div class="toolbar" style="margin:0">
          <div class="toolbar-group" style="flex:1">
            <input v-model="testEmailTo" type="email" placeholder="输入测试收件邮箱（保存配置后点击发信测试连通性）" style="flex:1" />
          </div>
          <button type="button" class="btn soft" :disabled="sendingTestMail" @click="sendTestMail">
            <Send :size="14" /> {{ sendingTestMail ? '发信中...' : '发送测试邮件' }}
          </button>
        </div>
      </div>
    </div>

    <div v-else class="card">
      <div class="card-header">
        <h3 class="card-title">全局外部服务密钥（TMDB / 易支付 / Stripe Webhook）</h3>
        <button type="button" class="btn primary sm" @click="saveKeys"><Save :size="13" /> 保存密钥</button>
      </div>
      <div class="card-body">
        <div class="form-grid">
          <label class="field">TMDB API Key <input v-model="sysKeys.tmdb_api_key" type="password" placeholder="填入后刮削可留空自动读取" /></label>
          <label class="field">易支付网关地址 <input v-model="sysKeys.epay_api_url" placeholder="https://pay.example.com" /></label>
          <label class="field">易支付商户 PID <input v-model="sysKeys.epay_pid" /></label>
          <label class="field">易支付商户密钥 Key <input v-model="sysKeys.epay_key" type="password" /></label>
          <label class="field">Stripe Webhook Secret <input v-model="sysKeys.stripe_webhook_secret" type="password" placeholder="whsec_..." /></label>
        </div>
      </div>
    </div>
  </section>
</template>
