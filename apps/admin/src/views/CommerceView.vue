<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import {
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Edit3,
  Plus,
  Save,
  Search,
  Shield,
  Trash2,
} from 'lucide-vue-next';
import { adminApi, type AdSlotItem, type AdminMemberItem, type CategoryTreeNode, type MemberGroupItem } from '../api/client';
import {
  activeTab,
  adminUsers,
  adSlots,
  cards,
  categoryTree,
  confirmAction,
  memberGroups,
  orders,
  pointLogs,
  refreshAll,
  toastError,
  toastSuccess,
  userFilterGroup,
  userFilterStatus,
  userPage,
  userSearch,
  userTotal,
  userTotalPages,
} from '../stores/adminStore';
import BaseDrawer from '../components/ui/BaseDrawer.vue';
import BaseSwitch from '../components/ui/BaseSwitch.vue';

// --- Admin Users ---
const editingMember = ref<AdminMemberItem | null>(null);
const memberForm = reactive({
  id: 0,
  username: '',
  nickname: '',
  email: '',
  group_id: 0,
  points: 0,
  vip_expire_at: '',
  status: 1,
  new_password: '',
});

async function changeUserPage(next: number) {
  userPage.value = Math.max(1, Math.min(userTotalPages.value, next));
  await refreshAll();
}

function openEditMember(u: AdminMemberItem) {
  editingMember.value = u;
  Object.assign(memberForm, {
    id: u.id,
    username: u.username,
    nickname: u.nickname,
    email: u.email,
    group_id: u.group_id,
    points: u.points,
    vip_expire_at: u.vip_expire_at ? u.vip_expire_at.slice(0, 16) : '',
    status: u.status,
    new_password: '',
  });
}

function addVIPDays(days: number) {
  const base = memberForm.vip_expire_at ? new Date(memberForm.vip_expire_at) : new Date();
  const start = isNaN(base.getTime()) || base.getTime() < Date.now() ? new Date() : base;
  const target = new Date(start.getTime() + days * 86400 * 1000);
  const pad = (n: number) => String(n).padStart(2, '0');
  memberForm.vip_expire_at = `${target.getFullYear()}-${pad(target.getMonth() + 1)}-${pad(target.getDate())}T${pad(target.getHours())}:${pad(target.getMinutes())}`;
}

async function saveMember() {
  try {
    await adminApi.updateUser(memberForm.id, {
      nickname: memberForm.nickname,
      email: memberForm.email,
      group_id: memberForm.group_id,
      points: memberForm.points,
      vip_expire_at: memberForm.vip_expire_at,
      status: memberForm.status,
      new_password: memberForm.new_password,
    });
    editingMember.value = null;
    toastSuccess('会员信息已保存（积分变动已自动写入审计账本）');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function toggleUserStatus(u: AdminMemberItem, active: boolean) {
  try {
    await adminApi.setUserStatus(u.id, active ? 1 : 0);
    u.status = active ? 1 : 0;
    toastSuccess(`会员 ${u.username} 已${active ? '解封启用' : '封禁停用'}`);
  } catch (err) {
    toastError(err);
  }
}

async function removeUser(u: AdminMemberItem) {
  if (!(await confirmAction({ title: '删除会员账号', message: `确认永久删除会员「${u.username}」？`, danger: true }))) return;
  try {
    await adminApi.deleteUser(u.id);
    toastSuccess(`会员 ${u.username} 已删除`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Member Groups & Per-Category Popedom Matrix ---
const flatCats = computed(() => {
  const rows: { node: CategoryTreeNode; isChild: boolean }[] = [];
  for (const r of categoryTree.value) {
    rows.push({ node: r, isChild: false });
    for (const c of r.children ?? []) rows.push({ node: c, isChild: true });
  }
  return rows;
});

const POPEDOM_PERMS = [
  { key: 'list', label: '列表页' },
  { key: 'detail', label: '内容页' },
  { key: 'play', label: '播放页' },
  { key: 'down', label: '下载页' },
  { key: 'trysee', label: '允许试看' },
];
const popedomGroup = ref<MemberGroupItem | null>(null);
const popedomDraft = reactive<Record<string, Record<string, boolean>>>({});

function openPopedom(g: MemberGroupItem) {
  popedomGroup.value = g;
  Object.keys(popedomDraft).forEach((k) => delete popedomDraft[k]);
  const existing = (g.category_popedom ?? {}) as Record<string, Record<string, boolean>>;
  for (const { node } of flatCats.value) {
    const cid = String(node.id);
    const cur = existing[cid] ?? {};
    popedomDraft[cid] = {
      list: cur.list ?? true,
      detail: cur.detail ?? true,
      play: cur.play ?? (g.can_watch_vip || g.level >= 1),
      down: cur.down ?? g.can_download,
      trysee: cur.trysee ?? g.trysee_sec > 0,
    };
  }
}

function applyPopedomPreset(mode: 'all' | 'play' | 'browse' | 'clear') {
  for (const cid of Object.keys(popedomDraft)) {
    if (mode === 'all') popedomDraft[cid] = { list: true, detail: true, play: true, down: true, trysee: true };
    else if (mode === 'play') popedomDraft[cid] = { list: true, detail: true, play: true, down: false, trysee: true };
    else if (mode === 'browse') popedomDraft[cid] = { list: true, detail: true, play: false, down: false, trysee: true };
    else popedomDraft[cid] = { list: false, detail: false, play: false, down: false, trysee: false };
  }
}

async function savePopedom() {
  if (!popedomGroup.value) return;
  try {
    await adminApi.updateMemberGroup(popedomGroup.value.id, {
      ...popedomGroup.value,
      category_popedom: JSON.parse(JSON.stringify(popedomDraft)),
    });
    popedomGroup.value = null;
    toastSuccess('分分类细粒度权限矩阵已保存生效！');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function saveGroup(g: MemberGroupItem) {
  try {
    await adminApi.updateMemberGroup(g.id, { ...g });
    toastSuccess(`会员组「${g.name}」多周期定价与权限已保存`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Orders / Cards / Ads ---
async function confirmOrder(orderNo: string) {
  try {
    await adminApi.markOrderPaid(orderNo);
    toastSuccess(`订单 ${orderNo} 已确认到账并发放权益`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

const cardGenForm = reactive({ card_type: 'vip_days', value: 30, count: 10, prefix: 'OVOD' });
async function generateCards() {
  try {
    const res = await adminApi.generateCards({ ...cardGenForm });
    toastSuccess(`成功批量生成 ${res.items.length} 张卡密`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function deleteCard(id: number) {
  try {
    await adminApi.deleteCard(id);
    toastSuccess('卡密已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function saveAd(ad: AdSlotItem) {
  try {
    await adminApi.saveAdSlot(ad.slot_key, { name: ad.name, html_code: ad.html_code, is_enabled: ad.is_enabled });
    toastSuccess(`广告位「${ad.name}」已保存`);
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <!-- 1. Users -->
  <section v-if="activeTab === 'users'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>会员账号管理 <span class="tag blue num">共 {{ userTotal }} 位</span></h1>
        <p>支持按账号/邮箱/邀请码检索、一键封禁解封、VIP 快捷延期与人工调整积分（记入账本）。</p>
      </div>
    </div>

    <div class="toolbar">
      <div class="toolbar-group">
        <select v-model.number="userFilterGroup" style="width:145px" @change="userPage = 1; refreshAll()">
          <option :value="0">全部会员组</option>
          <option v-for="g in memberGroups" :key="g.id" :value="g.id">{{ g.name }}</option>
        </select>
        <select v-model="userFilterStatus" style="width:120px" @change="userPage = 1; refreshAll()">
          <option value="">全部状态</option>
          <option value="1">正常</option>
          <option value="0">已封禁</option>
        </select>
        <input v-model="userSearch" placeholder="搜索账号 / 昵称 / 邮箱 / 邀请码..." style="width:240px" @keyup.enter="userPage = 1; refreshAll()" />
        <button type="button" class="btn secondary" @click="userPage = 1; refreshAll()"><Search :size="14" /> 筛选</button>
      </div>
    </div>

    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th>ID</th><th>账号 / 昵称 / 邮箱</th><th>会员组 & VIP 到期</th><th>积分</th><th>邀请码 / 拉新</th><th>状态</th><th>最后登录</th><th style="width:145px">操作</th></tr></thead>
        <tbody>
          <tr v-for="u in adminUsers" :key="u.id">
            <td><code>#{{ u.id }}</code></td>
            <td>
              <strong>{{ u.username }}</strong>
              <span v-if="u.role === 'super_admin'" class="tag red" style="margin-left:6px">超管</span>
              <div style="font-size:12px;color:var(--text-muted)">{{ u.nickname || '-' }} · {{ u.email }}</div>
            </td>
            <td>
              <span class="tag blue">{{ u.group_name }}</span>
              <div v-if="u.vip_expire_at" style="font-size:11.5px;color:var(--success);margin-top:2px">到期：{{ new Date(u.vip_expire_at).toLocaleDateString() }}</div>
            </td>
            <td class="num"><strong>{{ u.points }}</strong></td>
            <td><code>{{ u.invite_code || '-' }}</code> · <span class="num">{{ u.referral_count }} 人</span></td>
            <td><BaseSwitch :model-value="u.status === 1" size="sm" :disabled="u.role === 'super_admin'" @update:model-value="(val) => toggleUserStatus(u, val)" /></td>
            <td style="font-size:12px">{{ u.last_login_at ? new Date(u.last_login_at).toLocaleString() : '从未' }}<div style="color:var(--text-muted)">{{ u.last_login_ip || '-' }}</div></td>
            <td>
              <div class="ops">
                <button type="button" class="btn soft sm" @click="openEditMember(u)"><Edit3 :size="12" /> 编辑</button>
                <button v-if="u.role !== 'super_admin'" type="button" class="btn danger sm icon-only" @click="removeUser(u)"><Trash2 :size="12" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!adminUsers.length"><td colspan="8" class="empty-cell">暂无匹配的会员记录</td></tr>
        </tbody>
      </table>
      <div class="pager-bar">
        <span class="num">第 {{ userPage }} / {{ userTotalPages }} 页 · 共 {{ userTotal }} 位会员</span>
        <div class="ops">
          <button type="button" class="btn secondary sm" :disabled="userPage <= 1" @click="changeUserPage(userPage - 1)"><ChevronLeft :size="14" /> 上一页</button>
          <button type="button" class="btn secondary sm" :disabled="userPage >= userTotalPages" @click="changeUserPage(userPage + 1)">下一页 <ChevronRight :size="14" /></button>
        </div>
      </div>
    </div>

    <BaseDrawer
      :open="!!editingMember"
      :title="`编辑会员 — ${memberForm.username} (#${memberForm.id})`"
      subtitle="修改会员组、积分余额、VIP 有效期或重置登录密码"
      size="md"
      @close="editingMember = null"
    >
      <div class="form-grid">
        <label class="field">昵称 <input v-model="memberForm.nickname" /></label>
        <label class="field">邮箱 <input v-model="memberForm.email" /></label>
        <label class="field">所属会员组
          <select v-model.number="memberForm.group_id">
            <option v-for="g in memberGroups" :key="g.id" :value="g.id">{{ g.name }} (Lv.{{ g.level }})</option>
          </select>
        </label>
        <label class="field">当前积分（变动自动入账本） <input v-model.number="memberForm.points" type="number" /></label>
        <label class="field">账号状态
          <select v-model.number="memberForm.status">
            <option :value="1">正常启用</option>
            <option :value="0">封禁停用</option>
          </select>
        </label>
        <label class="field">重置登录密码（留空不改） <input v-model="memberForm.new_password" type="password" placeholder="至少 6 位" /></label>
      </div>
      <label class="field" style="margin-top:14px">VIP 到期时间
        <div class="inline-row">
          <input v-model="memberForm.vip_expire_at" type="datetime-local" style="flex:1" />
          <button type="button" class="btn soft sm" @click="addVIPDays(30)">+30天</button>
          <button type="button" class="btn soft sm" @click="addVIPDays(365)">+1年</button>
          <button type="button" class="btn danger sm" @click="memberForm.vip_expire_at = ''">清空</button>
        </div>
      </label>
      <template #footer>
        <button type="button" class="btn secondary" @click="editingMember = null">取消</button>
        <button type="button" class="btn primary" @click="saveMember">保存会员修改</button>
      </template>
    </BaseDrawer>
  </section>

  <!-- 2. Member Groups + Category Popedom Matrix + Point Ledger -->
  <section v-else-if="activeTab === 'groups'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>会员组多周期积分定价、分分类权限矩阵与积分账本</h1>
        <p>支持包天/包周/包月/包年四周期自助积分兑换，并按分类精细控制 5 维访问与播放权限。</p>
      </div>
    </div>

    <div v-for="g in memberGroups" :key="g.id" class="card" style="margin-bottom:14px">
      <div class="card-header">
        <h3 class="card-title">{{ g.name }} <code>{{ g.code }}</code> <span class="tag purple">Lv.{{ g.level }}</span></h3>
        <div class="ops">
          <button type="button" class="btn soft sm" @click="openPopedom(g)"><Shield :size="13" /> 分分类权限矩阵</button>
          <button type="button" class="btn primary sm" @click="saveGroup(g)"><Save :size="13" /> 保存定价与特权</button>
        </div>
      </div>
      <div class="card-body">
        <div class="form-grid cols-4" style="margin-bottom:14px">
          <label class="field">显示名称 <input v-model="g.name" /></label>
          <label class="field">包天积分 (1天) <input v-model.number="g.points_day" type="number" min="0" /></label>
          <label class="field">包周积分 (7天) <input v-model.number="g.points_week" type="number" min="0" /></label>
          <label class="field">包月积分 (30天) <input v-model.number="g.points_month" type="number" min="0" /></label>
          <label class="field">包年积分 (365天) <input v-model.number="g.points_year" type="number" min="0" /></label>
          <label class="field">全局试看秒数 <input v-model.number="g.trysee_sec" type="number" min="0" /></label>
          <label class="field">TVOD 点播折扣 (%) <input v-model.number="g.discount_pct" type="number" min="10" max="100" /></label>
          <label class="field">默认升级积分 <input v-model.number="g.upgrade_points" type="number" min="0" /></label>
        </div>
        <div class="switch-grid">
          <BaseSwitch v-model="g.can_watch_vip" label="畅看 VIP 剧集" />
          <BaseSwitch v-model="g.can_download" label="允许网盘下载" />
          <BaseSwitch v-model="g.ad_free" label="全站免广告" />
          <BaseSwitch v-model="g.is_enabled" label="启用该会员组" />
        </div>
      </div>
    </div>

    <div class="card" style="margin-top:20px">
      <div class="card-header"><h3 class="card-title">全站积分收支审计明细账本</h3></div>
      <div style="overflow-x:auto">
        <table class="data-table">
          <thead><tr><th>ID</th><th>用户ID</th><th>变动积分</th><th>结余</th><th>业务类型</th><th>备注</th><th>时间</th></tr></thead>
          <tbody>
            <tr v-for="pl in pointLogs" :key="pl.id">
              <td><code>#{{ pl.id }}</code></td>
              <td class="num">UID {{ pl.user_id }}</td>
              <td class="num"><strong :style="{ color: pl.change_amount >= 0 ? 'var(--success)' : 'var(--danger)' }">{{ pl.change_amount >= 0 ? '+' : '' }}{{ pl.change_amount }}</strong></td>
              <td class="num">{{ pl.balance_after }}</td>
              <td><code>{{ pl.action }}</code></td>
              <td>{{ pl.remark }}</td>
              <td>{{ new Date(pl.created_at).toLocaleString() }}</td>
            </tr>
            <tr v-if="!pointLogs.length"><td colspan="7" class="empty-cell">暂无积分账本记录</td></tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Drawer: Per-Category 5D Popedom Matrix -->
    <BaseDrawer
      :open="!!popedomGroup"
      :title="`分分类细粒度权限矩阵 — ${popedomGroup?.name || ''}`"
      subtitle="按树形分类精细勾选 列表 / 详情 / 播放 / 下载 / 试看 五维权限，实时生效于播放与访问链路"
      size="lg"
      @close="popedomGroup = null"
    >
      <div class="toolbar">
        <div class="toolbar-group">
          <button type="button" class="btn soft sm" @click="applyPopedomPreset('all')">一键全权</button>
          <button type="button" class="btn secondary sm" @click="applyPopedomPreset('play')">允许播放</button>
          <button type="button" class="btn secondary sm" @click="applyPopedomPreset('browse')">仅列表详情+试看</button>
          <button type="button" class="btn danger sm" @click="applyPopedomPreset('clear')">清空全部</button>
        </div>
      </div>
      <div class="popedom-matrix">
        <div class="popedom-row head">
          <span>分类节点</span>
          <span v-for="p in POPEDOM_PERMS" :key="p.key">{{ p.label }}</span>
        </div>
        <div v-for="{ node, isChild } in flatCats" :key="node.id" class="popedom-row" :class="{ child: isChild }">
          <span><span v-if="isChild" class="tree-branch">├</span><strong>{{ node.name }}</strong> <code style="margin-left:4px">#{{ node.id }}</code></span>
          <label v-for="p in POPEDOM_PERMS" :key="p.key" class="popedom-cell">
            <input v-model="popedomDraft[String(node.id)][p.key]" type="checkbox" /> {{ p.label }}
          </label>
        </div>
      </div>
      <template #footer>
        <button type="button" class="btn secondary" @click="popedomGroup = null">取消</button>
        <button type="button" class="btn primary" @click="savePopedom">保存分分类权限矩阵</button>
      </template>
    </BaseDrawer>
  </section>

  <!-- 3. Orders -->
  <section v-else-if="activeTab === 'orders'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>在线支付订单与单部点播 (TVOD) 财务</h1>
        <p>实时记录易支付、Stripe Webhook 及单部点播订单，支持管理员人工核销到账。</p>
      </div>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th>订单号</th><th>用户ID</th><th>商品名称</th><th>金额</th><th>支付渠道</th><th>状态</th><th>创建时间</th><th>操作</th></tr></thead>
        <tbody>
          <tr v-for="o in orders" :key="o.id">
            <td><code>{{ o.order_no }}</code></td>
            <td class="num">#{{ o.user_id }}</td>
            <td><strong>{{ o.product_name }}</strong></td>
            <td class="num"><strong>¥{{ (o.amount_cents / 100).toFixed(2) }}</strong></td>
            <td><code>{{ o.gateway }}</code></td>
            <td><span class="tag" :class="o.status === 'paid' ? 'green' : 'amber'">{{ o.status === 'paid' ? '已支付' : '待支付' }}</span></td>
            <td>{{ new Date(o.created_at).toLocaleString() }}</td>
            <td>
              <button v-if="o.status === 'pending'" type="button" class="btn primary sm" @click="confirmOrder(o.order_no)">
                <CheckCircle2 :size="12" /> 确认到账
              </button>
            </td>
          </tr>
          <tr v-if="!orders.length"><td colspan="8" class="empty-cell">暂无在线订单记录</td></tr>
        </tbody>
      </table>
    </div>
  </section>

  <!-- 4. Cards -->
  <section v-else-if="activeTab === 'cards'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>VIP 会员与积分卡密管理</h1>
        <p>批量生成防撞兑换卡密，会员可在个人中心自助核销升级 VIP 或充值积分。</p>
      </div>
    </div>
    <form class="toolbar" @submit.prevent="generateCards">
      <div class="toolbar-group">
        <select v-model="cardGenForm.card_type" style="width:150px">
          <option value="vip_days">VIP 会员天数</option>
          <option value="points">积分充值</option>
        </select>
        <input v-model.number="cardGenForm.value" type="number" placeholder="面额" style="width:110px" />
        <input v-model.number="cardGenForm.count" type="number" placeholder="数量" style="width:100px" />
        <input v-model="cardGenForm.prefix" placeholder="前缀如 OVOD" style="width:120px" />
      </div>
      <button type="submit" class="btn primary"><Plus :size="15" /> 批量生成卡密</button>
    </form>
    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th>ID</th><th>卡密兑换码</th><th>类型与面额</th><th>批次</th><th>状态</th><th style="width:90px">操作</th></tr></thead>
        <tbody>
          <tr v-for="c in cards" :key="c.id">
            <td><code>#{{ c.id }}</code></td>
            <td><code>{{ c.code }}</code></td>
            <td class="num">{{ c.card_type === 'vip_days' ? `${c.value} 天 VIP` : `${c.value} 积分` }}</td>
            <td>{{ c.batch_no }}</td>
            <td><span class="tag" :class="c.used_by ? 'red' : 'green'">{{ c.used_by ? `已核销 (UID:${c.used_by})` : '可用' }}</span></td>
            <td><button type="button" class="btn danger sm icon-only" @click="deleteCard(c.id)"><Trash2 :size="12" /></button></td>
          </tr>
          <tr v-if="!cards.length"><td colspan="6" class="empty-cell">尚未生成卡密</td></tr>
        </tbody>
      </table>
    </div>
  </section>

  <!-- 5. Ads -->
  <section v-else-if="activeTab === 'ads'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>可视化广告位管理</h1>
        <p>支持全站横幅与播放器上方 HTML / JS 联盟代码投放，免广告会员组自动隐藏。</p>
      </div>
    </div>
    <div v-for="ad in adSlots" :key="ad.slot_key" class="card" style="margin-bottom:14px">
      <div class="card-header">
        <h3 class="card-title">{{ ad.name }} <code>{{ ad.slot_key }}</code></h3>
        <div class="ops">
          <BaseSwitch v-model="ad.is_enabled" label="启用投放" size="sm" />
          <button type="button" class="btn primary sm" @click="saveAd(ad)"><Save :size="13" /> 保存</button>
        </div>
      </div>
      <div class="card-body">
        <textarea v-model="ad.html_code" rows="3" placeholder="粘贴 HTML 横幅或 JS 联盟广告代码..." style="font-family:var(--font-mono)" />
      </div>
    </div>
  </section>
</template>
