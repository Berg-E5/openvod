<script setup lang="ts">
import { computed, ref } from 'vue';
import {
  ChevronRight,
  ExternalLink,
  Layers,
  LogOut,
  Menu,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Search,
  ShieldCheck,
  Sparkles,
  Sun,
} from 'lucide-vue-next';
import { getDomain, getDomainItems, getNavItem, getVisibleDomains, type DomainKey } from '../../config/navigation';
import {
  activeDomain,
  activeTab,
  commandPaletteOpen,
  currentUser,
  getDomainBadge,
  getTabBadge,
  governance,
  logoutAdmin,
  mobileMenuOpen,
  navigate,
  refreshAll,
  refreshing,
  setWorkspaceMode,
  sidebarCollapsed,
  sseConnected,
  toggleUITheme,
  uiTheme,
  workspaceMode,
} from '../../stores/adminStore';
import BaseConfirm from '../ui/BaseConfirm.vue';
import CommandPalette from '../ui/CommandPalette.vue';
import NavIcon from '../ui/NavIcon.vue';
import ToastStack from '../ui/ToastStack.vue';

const userMenuOpen = ref(false);

const visibleDomains = computed(() => getVisibleDomains(workspaceMode.value));
const currentDomainConfig = computed(() => getDomain(activeDomain.value));
const currentNavItem = computed(() => getNavItem(activeTab.value));
const currentSubItems = computed(() => getDomainItems(activeDomain.value, workspaceMode.value));

function switchDomain(domainId: DomainKey) {
  const items = getDomainItems(domainId, workspaceMode.value);
  const dom = getDomain(domainId);
  navigate(items[0]?.id ?? dom.defaultTab);
}

function changeWorkspaceMode(mode: 'clean' | 'pro') {
  setWorkspaceMode(mode);
  if (mode === 'clean' && !getNavItem(activeTab.value).core) {
    navigate('dashboard');
  }
}
</script>

<template>
  <div class="shell" :class="{ collapsed: sidebarCollapsed }">
    <!-- 1. Sticky Top Domain Header Bar (56px) -->
    <header class="topbar">
      <div class="topbar-left">
        <button type="button" class="btn text icon-only mobile-only" aria-label="打开导航" @click="mobileMenuOpen = !mobileMenuOpen">
          <Menu :size="18" />
        </button>

        <button type="button" class="brand-btn" @click="navigate('dashboard')">
          <span class="brand-mark" aria-hidden="true">
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none">
              <rect x="2" y="2" width="20" height="20" rx="6" fill="currentColor" />
              <path d="M9.5 8.2L16.5 12L9.5 15.8V8.2Z" fill="#ffffff" />
            </svg>
          </span>
          <span class="brand-text">
            <strong>OpenVOD</strong>
            <span class="brand-ver">v2.1</span>
          </span>
        </button>

        <nav class="domain-nav" aria-label="一级业务域">
          <button
            v-for="dom in visibleDomains"
            :key="dom.id"
            type="button"
            class="domain-tab"
            :class="{ active: activeDomain === dom.id }"
            @click="switchDomain(dom.id)"
          >
            <NavIcon :name="dom.icon" :size="15" />
            <span>{{ dom.label }}</span>
            <span v-if="getDomainBadge(dom.id) > 0" class="nav-badge">{{ getDomainBadge(dom.id) }}</span>
          </button>
        </nav>
      </div>

      <div class="topbar-right">
        <button type="button" class="cmd-trigger" @click="commandPaletteOpen = true">
          <Search :size="14" />
          <span class="cmd-trigger-text">快速跳转 / 搜索...</span>
          <kbd>Ctrl K</kbd>
        </button>

        <span
          v-if="governance.maintenance_mode"
          class="tag amber"
          style="cursor:pointer"
          title="站点正处于维护模式，点击前往关闭"
          @click="navigate('operations')"
        >
          维护模式中
        </span>

        <span class="sse-pill" :class="{ online: sseConnected }" :title="sseConnected ? 'FFmpeg SSE 实时转码通道在线' : 'SSE 重连中'">
          <span class="sse-dot" />
          <span class="sse-text">{{ sseConnected ? '在线' : '重连' }}</span>
        </span>

        <a href="/" target="_blank" class="btn text sm" title="打开 SSR 影院前台">
          <ExternalLink :size="14" />
          <span class="hide-sm">前台</span>
        </a>

        <button
          type="button"
          class="btn text icon-only"
          :title="uiTheme === 'light' ? '切换深色模式' : '切换浅色模式'"
          @click="toggleUITheme"
        >
          <Moon v-if="uiTheme === 'light'" :size="16" />
          <Sun v-else :size="16" />
        </button>

        <div class="user-dropdown-wrap">
          <button type="button" class="user-chip" @click="userMenuOpen = !userMenuOpen">
            <span class="user-avatar">{{ (currentUser?.username || 'A').slice(0, 1).toUpperCase() }}</span>
            <span class="user-name hide-sm">{{ currentUser?.username }}</span>
          </button>
          <div v-if="userMenuOpen" class="user-menu" @click="userMenuOpen = false">
            <div class="user-menu-head">
              <strong>{{ currentUser?.nickname || currentUser?.username }}</strong>
              <small>{{ currentUser?.role }}</small>
            </div>
            <button type="button" class="user-menu-item" @click="navigate('security')">
              <ShieldCheck :size="14" /> 安全 2FA 与审计
            </button>
            <button type="button" class="user-menu-item danger" @click="logoutAdmin">
              <LogOut :size="14" /> 退出控制台
            </button>
          </div>
        </div>
      </div>
    </header>

    <div class="shell-body">
      <!-- Mobile Drawer Backdrop -->
      <div v-if="mobileMenuOpen" class="mobile-backdrop" @click="mobileMenuOpen = false" />

      <!-- 2. Left Collapsible 2nd-Level Sub-Sidebar -->
      <aside class="sidebar" :class="{ open: mobileMenuOpen }">
        <div class="sidebar-domain-head">
          <span v-if="!sidebarCollapsed" class="sidebar-domain-title">{{ currentDomainConfig.label }}</span>
          <button
            type="button"
            class="btn text icon-only sm desktop-only"
            :title="sidebarCollapsed ? '展开菜单' : '收起菜单'"
            @click="sidebarCollapsed = !sidebarCollapsed"
          >
            <PanelLeftOpen v-if="sidebarCollapsed" :size="16" />
            <PanelLeftClose v-else :size="16" />
          </button>
        </div>

        <!-- Mobile domain switcher inside drawer -->
        <div class="mobile-domain-list mobile-only">
          <button
            v-for="dom in visibleDomains"
            :key="dom.id"
            type="button"
            class="mobile-dom-pill"
            :class="{ active: activeDomain === dom.id }"
            @click="switchDomain(dom.id)"
          >
            {{ dom.label }}
          </button>
        </div>

        <nav class="sub-menu" aria-label="二级功能导航">
          <button
            v-for="item in currentSubItems"
            :key="item.id"
            type="button"
            class="sub-menu-item"
            :class="{ active: activeTab === item.id }"
            :title="sidebarCollapsed ? item.label : undefined"
            @click="navigate(item.id)"
          >
            <NavIcon :name="item.icon" :size="17" class="sub-icon" />
            <span v-if="!sidebarCollapsed" class="sub-label">{{ item.label }}</span>
            <span v-if="!sidebarCollapsed && getTabBadge(item.id) > 0" class="nav-badge">{{ getTabBadge(item.id) }}</span>
          </button>
        </nav>

        <div v-if="!sidebarCollapsed" class="sidebar-foot">
          <div class="mode-switch" role="group" aria-label="工作区模式切换">
            <button
              type="button"
              class="mode-btn"
              :class="{ active: workspaceMode === 'clean' }"
              title="精简核心模式：聚焦日常高频的 13 个核心页面"
              @click="changeWorkspaceMode('clean')"
            >
              <Sparkles :size="12" /> 精简模式
            </button>
            <button
              type="button"
              class="mode-btn"
              :class="{ active: workspaceMode === 'pro' }"
              title="完整专业模式：展示含会员商业、插件沙箱在内的全部 24 个页面"
              @click="changeWorkspaceMode('pro')"
            >
              <Layers :size="12" /> 完整模式
            </button>
          </div>
          <div class="sidebar-tip">
            <span>快捷检索</span>
            <kbd>Ctrl+K</kbd>
          </div>
        </div>
        <div v-else class="sidebar-foot-mini">
          <button
            type="button"
            class="btn text icon-only sm"
            :title="workspaceMode === 'clean' ? '当前：精简模式（点击切换完整模式）' : '当前：完整模式（点击切换精简模式）'"
            @click="changeWorkspaceMode(workspaceMode === 'clean' ? 'pro' : 'clean')"
          >
            <Sparkles v-if="workspaceMode === 'clean'" :size="15" />
            <Layers v-else :size="15" />
          </button>
        </div>
      </aside>

      <!-- 3. Workspace Main Area -->
      <main class="workspace" @click="userMenuOpen = false">
        <div class="breadcrumb-bar">
          <div class="breadcrumb">
            <span class="bc-domain">{{ currentDomainConfig.label }}</span>
            <ChevronRight :size="14" class="bc-sep" />
            <span class="bc-page">{{ currentNavItem.label }}</span>
            <span class="bc-desc hide-sm">— {{ currentNavItem.desc }}</span>
          </div>
          <button type="button" class="btn secondary sm" :disabled="refreshing" @click="refreshAll">
            <RefreshCw :size="13" :class="{ spin: refreshing }" />
            <span>{{ refreshing ? '同步中' : '刷新' }}</span>
          </button>
        </div>

        <div class="workspace-content">
          <slot />
        </div>
      </main>
    </div>

    <CommandPalette />
    <ToastStack />
    <BaseConfirm />
  </div>
</template>

<style scoped>
.shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--bg-canvas);
}

/* Top Bar */
.topbar {
  position: sticky;
  top: 0;
  z-index: 60;
  height: var(--topbar-h);
  background: var(--bg-surface);
  border-bottom: 1px solid var(--border-color);
  padding: 0 18px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.topbar-left, .topbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.brand-btn {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  border: none;
  background: transparent;
  padding: 4px 6px 4px 0;
  cursor: pointer;
  color: var(--text-primary);
  margin-right: 6px;
}
.brand-mark {
  color: var(--brand);
  display: grid;
  place-items: center;
}
.brand-text {
  display: inline-flex;
  align-items: baseline;
  gap: 5px;
  font-size: 16px;
  letter-spacing: -0.02em;
}
.brand-ver {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--brand-soft);
  color: var(--brand);
}

.domain-nav {
  display: flex;
  align-items: center;
  gap: 2px;
  height: var(--topbar-h);
}
.domain-tab {
  position: relative;
  height: 36px;
  padding: 0 12px;
  border-radius: 8px;
  border: none;
  background: transparent;
  color: var(--text-secondary);
  font-family: inherit;
  font-size: 13.5px;
  font-weight: 500;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
  transition: background-color 0.14s ease, color 0.14s ease;
  white-space: nowrap;
}
.domain-tab:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.domain-tab.active {
  background: var(--brand-soft);
  color: var(--brand);
  font-weight: 600;
}

.nav-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 17px;
  height: 17px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--danger);
  color: #ffffff;
  font-size: 10.5px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.cmd-trigger {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  border: 1px solid var(--border-color);
  background: var(--bg-subtle);
  color: var(--text-muted);
  font-size: 12.5px;
  white-space: nowrap;
  flex-shrink: 0;
  cursor: pointer;
  transition: border-color 0.15s ease, color 0.15s ease;
}
.cmd-trigger:hover {
  border-color: var(--brand);
  color: var(--text-primary);
}
.cmd-trigger kbd {
  font-family: var(--font-mono);
  font-size: 10.5px;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
}

.sse-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 8px;
  border-radius: 999px;
  font-size: 11.5px;
  white-space: nowrap;
  flex-shrink: 0;
  background: var(--bg-subtle);
  border: 1px solid var(--border-color);
  color: var(--text-muted);
}
.sse-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--warning);
}
.sse-pill.online .sse-dot {
  background: var(--success);
}
.sse-pill.online {
  color: var(--success);
}

.user-dropdown-wrap { position: relative; }
.user-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 10px 0 4px;
  border-radius: 999px;
  border: 1px solid var(--border-color);
  background: var(--bg-surface);
  color: var(--text-primary);
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
}
.user-chip:hover { border-color: var(--brand); }
.user-avatar {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: var(--brand);
  color: #ffffff;
  font-size: 12px;
  font-weight: 700;
  display: grid;
  place-items: center;
}
.user-menu {
  position: absolute;
  top: 40px;
  right: 0;
  width: 190px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 10px;
  box-shadow: var(--shadow-md);
  padding: 6px;
  z-index: 80;
}
.user-menu-head {
  padding: 8px 10px;
  border-bottom: 1px solid var(--border-subtle);
  margin-bottom: 4px;
}
.user-menu-head strong { display: block; font-size: 13px; }
.user-menu-head small { color: var(--text-muted); font-size: 11.5px; }
.user-menu-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 6px;
  border: none;
  background: transparent;
  color: var(--text-primary);
  font-size: 13px;
  cursor: pointer;
}
.user-menu-item:hover { background: var(--bg-hover); }
.user-menu-item.danger { color: var(--danger); }

/* Shell Body + Sidebar */
.shell-body {
  flex: 1;
  display: flex;
  min-height: calc(100vh - var(--topbar-h));
}

.sidebar {
  width: var(--sidebar-w);
  flex-shrink: 0;
  background: var(--bg-surface);
  border-right: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  padding: 12px 10px;
  transition: width 0.2s ease;
  position: sticky;
  top: var(--topbar-h);
  height: calc(100vh - var(--topbar-h));
}
.shell.collapsed .sidebar {
  width: var(--sidebar-collapsed-w);
}

.sidebar-domain-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 8px 10px;
  margin-bottom: 6px;
  border-bottom: 1px solid var(--border-subtle);
}
.shell.collapsed .sidebar-domain-head {
  justify-content: center;
  padding: 4px 0 10px;
}
.sidebar-domain-title {
  font-size: 12px;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--text-muted);
}

.sub-menu {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
  overflow-y: auto;
}
.sub-menu-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 11px;
  border-radius: 8px;
  border: none;
  background: transparent;
  color: var(--text-secondary);
  font-family: inherit;
  font-size: 13.5px;
  font-weight: 500;
  cursor: pointer;
  text-align: left;
  transition: background-color 0.14s ease, color 0.14s ease;
}
.shell.collapsed .sub-menu-item {
  justify-content: center;
  padding: 10px 0;
}
.sub-menu-item:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.sub-menu-item.active {
  background: var(--brand-soft);
  color: var(--brand);
  font-weight: 600;
}
.sub-icon { flex-shrink: 0; }
.sub-label { flex: 1; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

.sidebar-foot {
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sidebar-foot-mini {
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
  display: flex;
  justify-content: center;
}
.mode-switch {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 4px;
  padding: 3px;
  border-radius: 9px;
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
}
.mode-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 5px 6px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--text-muted);
  font-family: inherit;
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.14s ease, color 0.14s ease, box-shadow 0.14s ease;
  white-space: nowrap;
}
.mode-btn:hover {
  color: var(--text-primary);
}
.mode-btn.active {
  background: var(--bg-surface);
  color: var(--brand);
  font-weight: 600;
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.08);
}
.sidebar-tip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 7px 10px;
  border-radius: 8px;
  background: var(--bg-subtle);
  font-size: 12px;
  color: var(--text-muted);
}
.sidebar-tip kbd {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
}

/* Workspace */
.workspace {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.breadcrumb-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 24px;
  background: var(--bg-surface);
  border-bottom: 1px solid var(--border-subtle);
}
.breadcrumb {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}
.bc-domain { color: var(--text-muted); }
.bc-sep { color: var(--border-strong); }
.bc-page { font-weight: 600; color: var(--text-primary); }
.bc-desc { color: var(--text-muted); font-size: 12.5px; }

.workspace-content {
  padding: 20px 24px 32px;
  max-width: 1520px;
  width: 100%;
  margin: 0 auto;
}

.spin { animation: spin 0.9s linear infinite; }
@keyframes spin { from { transform: rotate(0deg); } to { transform: rotate(360deg); } }

.mobile-only { display: none; }
.mobile-backdrop { display: none; }

@media (max-width: 1120px) {
  .domain-nav { display: none; }
  .mobile-only { display: inline-flex; }
  .desktop-only { display: none; }
  .cmd-trigger-text, .sse-text { display: none; }
  .sidebar {
    position: fixed;
    top: var(--topbar-h);
    left: 0;
    bottom: 0;
    z-index: 75;
    transform: translateX(-100%);
    transition: transform 0.22s ease;
    width: 248px !important;
  }
  .sidebar.open { transform: translateX(0); box-shadow: var(--shadow-md); }
  .mobile-backdrop {
    display: block;
    position: fixed;
    inset: 0;
    z-index: 70;
    background: var(--bg-overlay);
  }
  .mobile-domain-list {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    padding-bottom: 10px;
    margin-bottom: 8px;
    border-bottom: 1px solid var(--border-subtle);
  }
  .mobile-dom-pill {
    padding: 4px 10px;
    border-radius: 999px;
    border: 1px solid var(--border-color);
    background: var(--bg-subtle);
    color: var(--text-secondary);
    font-size: 12px;
    cursor: pointer;
  }
  .mobile-dom-pill.active {
    background: var(--brand);
    border-color: var(--brand);
    color: #ffffff;
  }
}

@media (max-width: 640px) {
  .hide-sm { display: none; }
  .breadcrumb-bar { padding: 10px 14px; }
  .workspace-content { padding: 14px 14px 24px; }
}
</style>
