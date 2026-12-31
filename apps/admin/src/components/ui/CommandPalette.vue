<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { ArrowRight, ExternalLink, Moon, RefreshCw, Search, Sun, Zap } from 'lucide-vue-next';
import { adminApi } from '../../api/client';
import { getDomain, NAV_ITEMS, type TabKey } from '../../config/navigation';
import {
  commandPaletteOpen,
  navigate,
  refreshAll,
  toastError,
  toastSuccess,
  toggleUITheme,
  uiTheme,
  videos,
} from '../../stores/adminStore';
import NavIcon from './NavIcon.vue';

interface PaletteAction {
  id: string;
  group: string;
  title: string;
  subtitle: string;
  icon: string;
  run: () => void;
}

const query = ref('');
const selectedIdx = ref(0);
const inputRef = ref<HTMLInputElement | null>(null);

const allItems = computed<PaletteAction[]>(() => {
  const q = query.value.trim().toLowerCase();
  const list: PaletteAction[] = [];

  // 1. Navigation pages
  for (const item of NAV_ITEMS) {
    const dom = getDomain(item.domain);
    const hay = `${item.label} ${item.desc} ${dom.label} ${item.keywords.join(' ')}`.toLowerCase();
    if (!q || hay.includes(q)) {
      list.push({
        id: 'nav:' + item.id,
        group: '功能导航',
        title: item.label,
        subtitle: `${dom.label} · ${item.desc}`,
        icon: item.icon,
        run: () => navigate(item.id as TabKey),
      });
    }
  }

  // 2. Quick Operations
  const quickOps: PaletteAction[] = [
    {
      id: 'op:smart-optimize',
      group: '快捷操作',
      title: '一键美化播放线路名并测速优选排序',
      subtitle: 'POST /api/v1/admin/play-sources/smart-optimize',
      icon: 'Zap',
      run: async () => {
        try {
          const r = await adminApi.smartOptimizePlaySources({ auto_rename: true, auto_probe: true, auto_sort: true });
          toastSuccess(`智能优选完成：美化 ${r.renamed} 条名称，健康 ${r.healthy} 条`);
          void refreshAll();
        } catch (err) {
          toastError(err);
        }
      },
    },
    {
      id: 'op:refresh',
      group: '快捷操作',
      title: '刷新全站控制台数据',
      subtitle: '同步最新片库、采集日志、订单与审核队列',
      icon: 'RefreshCw',
      run: () => void refreshAll(),
    },
    {
      id: 'op:flush',
      group: '快捷操作',
      title: '立即刷盘点击量缓冲 & 校验日/周/月榜',
      subtitle: 'POST /api/v1/admin/ops/flush-hits',
      icon: 'Zap',
      run: async () => {
        try {
          const r = await adminApi.flushHitsBuffer();
          toastSuccess(`点击量已刷盘（同步 ${r.flushed_videos} 部影片）`);
          void refreshAll();
        } catch (err) {
          toastError(err);
        }
      },
    },
    {
      id: 'op:purge-cache',
      group: '快捷操作',
      title: '清理全站热点页面与 ViewModel 缓存',
      subtitle: 'POST /api/v1/admin/ops/purge-cache',
      icon: 'Zap',
      run: async () => {
        try {
          const r = await adminApi.purgeCache();
          toastSuccess(`全站热点缓存已即时失效 (Epoch: ${r.epoch})`);
        } catch (err) {
          toastError(err);
        }
      },
    },
    {
      id: 'op:theme',
      group: '快捷操作',
      title: uiTheme.value === 'light' ? '切换至深色护眼模式' : '切换至清爽浅色模式',
      subtitle: '即时切换后台外观主题',
      icon: uiTheme.value === 'light' ? 'Moon' : 'Sun',
      run: () => toggleUITheme(),
    },
    {
      id: 'op:front',
      group: '快捷操作',
      title: '打开 SSR 影院前台首页',
      subtitle: '在新标签页预览站点前台',
      icon: 'ExternalLink',
      run: () => window.open('/', '_blank'),
    },
  ];
  for (const op of quickOps) {
    if (!q || `${op.title} ${op.subtitle}`.toLowerCase().includes(q)) {
      list.push(op);
    }
  }

  // 3. Loaded Videos search match
  if (q.length >= 1) {
    for (const v of videos.value.slice(0, 20)) {
      if (`${v.title} ${v.slug} ${v.remarks}`.toLowerCase().includes(q)) {
        list.push({
          id: 'vid:' + v.id,
          group: '片库影片',
          title: `${v.title} (#${v.id})`,
          subtitle: `${v.release_year || ''} · ${v.region || ''} · ${v.remarks || 'HD'}`,
          icon: 'Film',
          run: () => navigate('videos'),
        });
      }
    }
  }

  return list.slice(0, 14);
});

watch(query, () => {
  selectedIdx.value = 0;
});

watch(commandPaletteOpen, async (open) => {
  if (open) {
    query.value = '';
    selectedIdx.value = 0;
    await nextTick();
    inputRef.value?.focus();
  }
});

function executeItem(item?: PaletteAction) {
  if (!item) return;
  commandPaletteOpen.value = false;
  item.run();
}

function onGlobalKey(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    commandPaletteOpen.value = !commandPaletteOpen.value;
    return;
  }
  if (!commandPaletteOpen.value) return;
  if (e.key === 'Escape') {
    commandPaletteOpen.value = false;
  } else if (e.key === 'ArrowDown') {
    e.preventDefault();
    selectedIdx.value = (selectedIdx.value + 1) % Math.max(1, allItems.value.length);
  } else if (e.key === 'ArrowUp') {
    e.preventDefault();
    selectedIdx.value = (selectedIdx.value - 1 + Math.max(1, allItems.value.length)) % Math.max(1, allItems.value.length);
  } else if (e.key === 'Enter') {
    e.preventDefault();
    executeItem(allItems.value[selectedIdx.value]);
  }
}

onMounted(() => window.addEventListener('keydown', onGlobalKey));
onUnmounted(() => window.removeEventListener('keydown', onGlobalKey));
</script>

<template>
  <Teleport to="body">
    <Transition name="cmd-fade">
      <div v-if="commandPaletteOpen" class="cmd-backdrop" @click.self="commandPaletteOpen = false">
        <div class="cmd-dialog" role="dialog" aria-modal="true" aria-label="快捷命令面板">
          <div class="cmd-input-row">
            <Search :size="17" class="cmd-search-icon" />
            <input
              ref="inputRef"
              v-model="query"
              type="text"
              class="cmd-input"
              placeholder="输入模块名、关键词或快捷操作（如：分类、采集、会员、刷盘）..."
            />
            <kbd class="cmd-kbd">ESC</kbd>
          </div>
          <div class="cmd-list">
            <button
              v-for="(item, idx) in allItems"
              :key="item.id"
              type="button"
              class="cmd-item"
              :class="{ active: idx === selectedIdx }"
              @mouseenter="selectedIdx = idx"
              @click="executeItem(item)"
            >
              <span class="cmd-item-icon">
                <RefreshCw v-if="item.icon === 'RefreshCw'" :size="15" />
                <Zap v-else-if="item.icon === 'Zap'" :size="15" />
                <Moon v-else-if="item.icon === 'Moon'" :size="15" />
                <Sun v-else-if="item.icon === 'Sun'" :size="15" />
                <ExternalLink v-else-if="item.icon === 'ExternalLink'" :size="15" />
                <NavIcon v-else :name="item.icon" :size="15" />
              </span>
              <span class="cmd-item-body">
                <span class="cmd-item-title">{{ item.title }}</span>
                <span class="cmd-item-sub">{{ item.subtitle }}</span>
              </span>
              <span class="cmd-item-group">{{ item.group }}</span>
              <ArrowRight v-if="idx === selectedIdx" :size="14" class="cmd-arrow" />
            </button>
            <div v-if="!allItems.length" class="cmd-empty">未找到匹配的页面或操作</div>
          </div>
          <div class="cmd-footer">
            <span><kbd>↑</kbd> <kbd>↓</kbd> 选择</span>
            <span><kbd>Enter</kbd> 打开</span>
            <span><kbd>Ctrl</kbd> + <kbd>K</kbd> 随时唤起</span>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.cmd-backdrop {
  position: fixed;
  inset: 0;
  z-index: 150;
  background: var(--bg-overlay);
  backdrop-filter: blur(3px);
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding: 10vh 16px 20px;
}
.cmd-dialog {
  width: 100%;
  max-width: 580px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 14px;
  box-shadow: var(--shadow-md);
  overflow: hidden;
}
.cmd-input-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--border-subtle);
}
.cmd-search-icon { color: var(--text-muted); flex-shrink: 0; }
.cmd-input {
  border: none !important;
  box-shadow: none !important;
  background: transparent !important;
  padding: 4px 0 !important;
  font-size: 14px !important;
}
.cmd-kbd, .cmd-footer kbd {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 5px;
  border: 1px solid var(--border-color);
  background: var(--bg-subtle);
  color: var(--text-muted);
}
.cmd-list {
  max-height: 380px;
  overflow-y: auto;
  padding: 6px;
}
.cmd-item {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 9px 12px;
  border-radius: 8px;
  border: none;
  background: transparent;
  color: var(--text-primary);
  text-align: left;
  cursor: pointer;
  transition: background-color 0.12s ease;
}
.cmd-item.active {
  background: var(--bg-active);
  color: var(--brand);
}
.cmd-item-icon {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  background: var(--bg-subtle);
  border: 1px solid var(--border-subtle);
  display: grid;
  place-items: center;
  color: var(--text-secondary);
  flex-shrink: 0;
}
.cmd-item.active .cmd-item-icon {
  background: var(--brand);
  border-color: var(--brand);
  color: #ffffff;
}
.cmd-item-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.cmd-item-title { font-size: 13.5px; font-weight: 600; }
.cmd-item-sub {
  font-size: 11.5px;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cmd-item-group {
  font-size: 11px;
  color: var(--text-muted);
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--bg-subtle);
}
.cmd-arrow { color: var(--brand); flex-shrink: 0; }
.cmd-empty { text-align: center; padding: 28px; color: var(--text-muted); font-size: 13px; }
.cmd-footer {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 9px 16px;
  border-top: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
  font-size: 11.5px;
  color: var(--text-muted);
}
.cmd-fade-enter-active, .cmd-fade-leave-active { transition: opacity 0.15s ease; }
.cmd-fade-enter-from, .cmd-fade-leave-to { opacity: 0; }
</style>
