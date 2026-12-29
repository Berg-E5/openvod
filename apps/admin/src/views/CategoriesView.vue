<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { ArrowRightLeft, Edit3, FolderPlus, Plus, Save, Trash2 } from 'lucide-vue-next';
import {
  adminApi,
  type CategoryInlinePatch,
  type CategoryItem,
  type CategoryTreeNode,
} from '../api/client';
import {
  categories,
  categoryTree,
  catModelFilter,
  confirmAction,
  refreshAll,
  toastError,
  toastSuccess,
} from '../stores/adminStore';
import BaseDrawer from '../components/ui/BaseDrawer.vue';
import BaseModal from '../components/ui/BaseModal.vue';
import BaseSwitch from '../components/ui/BaseSwitch.vue';

const selectedCatIds = ref<number[]>([]);
const showTransferModal = ref(false);
const transferTargetCatId = ref(0);
const drawerOpen = ref(false);

const catForm = reactive({
  id: 0,
  parent_id: 0,
  model_type: 'video',
  name: '',
  slug: '',
  cover_url: '',
  jump_url: '',
  tpl_list: '',
  tpl_detail: '',
  tpl_play: '',
  sort_order: 10,
  is_visible: true,
  seo_title: '',
  seo_keywords: '',
  seo_description: '',
  ext_genres: '',
  ext_regions: '',
  ext_languages: '',
  ext_years: '',
  ext_states: '',
  ext_versions: '',
});

const flatRows = computed(() => {
  const rows: { node: CategoryTreeNode; isChild: boolean }[] = [];
  for (const root of categoryTree.value) {
    rows.push({ node: root, isChild: false });
    for (const kid of root.children ?? []) {
      rows.push({ node: kid, isChild: true });
    }
  }
  return rows;
});

const topLevelCats = computed(() => categories.value.filter((c) => !c.parent_id));

function arrToCSV(val: unknown): string {
  if (Array.isArray(val)) return val.map((x) => String(x)).join(',');
  return typeof val === 'string' ? val : '';
}
function csvToArr(s: string): string[] {
  return s.split(/[,，\n]/).map((x) => x.trim()).filter(Boolean);
}

function toggleSelectAll(e: Event) {
  const checked = (e.target as HTMLInputElement).checked;
  selectedCatIds.value = checked ? flatRows.value.map((r) => r.node.id) : [];
}

function openCreate(parentId = 0) {
  Object.assign(catForm, {
    id: 0,
    parent_id: parentId,
    model_type: catModelFilter.value || 'video',
    name: '',
    slug: '',
    cover_url: '',
    jump_url: '',
    tpl_list: '',
    tpl_detail: '',
    tpl_play: '',
    sort_order: 10,
    is_visible: true,
    seo_title: '',
    seo_keywords: '',
    seo_description: '',
    ext_genres: '',
    ext_regions: '',
    ext_languages: '',
    ext_years: '',
    ext_states: '',
    ext_versions: '',
  });
  drawerOpen.value = true;
}

function openEdit(c: CategoryItem) {
  const fs = (c.filter_schema ?? {}) as Record<string, unknown>;
  Object.assign(catForm, {
    id: c.id,
    parent_id: c.parent_id ?? 0,
    model_type: c.model_type || 'video',
    name: c.name,
    slug: c.slug,
    cover_url: c.cover_url ?? '',
    jump_url: c.jump_url ?? '',
    tpl_list: c.tpl_list ?? '',
    tpl_detail: c.tpl_detail ?? '',
    tpl_play: c.tpl_play ?? '',
    sort_order: c.sort_order ?? 0,
    is_visible: c.is_visible ?? true,
    seo_title: c.seo_title ?? '',
    seo_keywords: c.seo_keywords ?? '',
    seo_description: c.seo_description ?? '',
    ext_genres: arrToCSV(fs.genres),
    ext_regions: arrToCSV(fs.regions),
    ext_languages: arrToCSV(fs.languages),
    ext_years: arrToCSV(fs.years),
    ext_states: arrToCSV(fs.states),
    ext_versions: arrToCSV(fs.versions),
  });
  drawerOpen.value = true;
}

async function saveDetail() {
  try {
    const filter_schema: Record<string, unknown> = {};
    if (catForm.ext_genres.trim()) filter_schema.genres = csvToArr(catForm.ext_genres);
    if (catForm.ext_regions.trim()) filter_schema.regions = csvToArr(catForm.ext_regions);
    if (catForm.ext_languages.trim()) filter_schema.languages = csvToArr(catForm.ext_languages);
    if (catForm.ext_years.trim()) filter_schema.years = csvToArr(catForm.ext_years);
    if (catForm.ext_states.trim()) filter_schema.states = csvToArr(catForm.ext_states);
    if (catForm.ext_versions.trim()) filter_schema.versions = csvToArr(catForm.ext_versions);

    const payload: Partial<CategoryItem> = {
      parent_id: catForm.parent_id,
      model_type: catForm.model_type,
      name: catForm.name.trim(),
      slug: catForm.slug.trim(),
      cover_url: catForm.cover_url.trim(),
      jump_url: catForm.jump_url.trim(),
      tpl_list: catForm.tpl_list.trim(),
      tpl_detail: catForm.tpl_detail.trim(),
      tpl_play: catForm.tpl_play.trim(),
      sort_order: catForm.sort_order,
      is_visible: catForm.is_visible,
      seo_title: catForm.seo_title.trim(),
      seo_keywords: catForm.seo_keywords.trim(),
      seo_description: catForm.seo_description.trim(),
      filter_schema,
    };
    if (catForm.id === 0) {
      await adminApi.createCategory(payload);
      toastSuccess(`分类「${payload.name}」已创建`);
    } else {
      await adminApi.updateCategory(catForm.id, payload);
      toastSuccess(`分类「${payload.name}」已保存`);
    }
    drawerOpen.value = false;
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function saveInlineBatch() {
  const patches: CategoryInlinePatch[] = flatRows.value.map(({ node }) => ({
    id: node.id,
    sort_order: Number(node.sort_order) || 0,
    name: node.name,
    slug: node.slug,
    is_visible: node.is_visible,
    tpl_list: node.tpl_list ?? '',
    tpl_detail: node.tpl_detail ?? '',
    tpl_play: node.tpl_play ?? '',
  }));
  if (!patches.length) return;
  try {
    const res = await adminApi.batchUpdateCategories(patches);
    toastSuccess(`已批量保存 ${res.updated} 个分类的行内排序、名称、Slug 与模板配置！`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function toggleVisibility(node: CategoryTreeNode, val: boolean) {
  try {
    await adminApi.setCategoriesStatus([node.id], val);
    node.is_visible = val;
    toastSuccess(`分类「${node.name}」已${val ? '启用' : '停用'}`);
  } catch (err) {
    toastError(err);
  }
}

async function batchStatus(visible: boolean) {
  if (!selectedCatIds.value.length) return toastError('请先勾选至少一个分类');
  try {
    const res = await adminApi.setCategoriesStatus(selectedCatIds.value, visible);
    selectedCatIds.value = [];
    toastSuccess(`已批量${visible ? '启用' : '停用'} ${res.affected} 个分类`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

function openTransfer() {
  if (!transferTargetCatId.value && categories.value.length) {
    transferTargetCatId.value = categories.value[0].id;
  }
  showTransferModal.value = true;
}

async function confirmTransfer() {
  if (!selectedCatIds.value.length || !transferTargetCatId.value) return toastError('请选择来源与目标分类');
  try {
    const res = await adminApi.transferCategoryData(selectedCatIds.value, transferTargetCatId.value);
    showTransferModal.value = false;
    selectedCatIds.value = [];
    toastSuccess(`数据转移完成！共迁移 ${res.moved_videos} 部影片至目标分类`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function removeCategory(id: number) {
  if (!(await confirmAction({ title: '删除分类节点', message: '确认删除该分类？若其下存在子分类系统将自动安全拦截。', danger: true }))) return;
  try {
    await adminApi.deleteCategory(id);
    toastSuccess('分类已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <section>
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>分类管理 <span class="tag blue num">{{ flatRows.length }} 节点</span></h1>
        <p>二级树形结构、实时影片数汇总、表格行内快编、一键数据转移与独立模板/SEO/筛选词配置。</p>
      </div>
      <div class="ops">
        <button type="button" class="btn secondary" @click="saveInlineBatch">
          <Save :size="14" /> 保存全部行内修改
        </button>
        <button type="button" class="btn primary" @click="openCreate(0)">
          <Plus :size="15" /> 添加顶级分类
        </button>
      </div>
    </div>

    <div class="toolbar">
      <div class="toolbar-group">
        <select v-model="catModelFilter" style="width:140px" @change="refreshAll()">
          <option value="">全部归属模型</option>
          <option value="video">视频模型</option>
          <option value="article">资讯模型</option>
          <option value="actor">明星模型</option>
        </select>
        <button type="button" class="btn secondary sm" :disabled="!selectedCatIds.length" @click="batchStatus(true)">
          批量启用 ({{ selectedCatIds.length }})
        </button>
        <button type="button" class="btn secondary sm" :disabled="!selectedCatIds.length" @click="batchStatus(false)">
          批量停用
        </button>
        <button type="button" class="btn soft sm" :disabled="!selectedCatIds.length" @click="openTransfer">
          <ArrowRightLeft :size="13" /> 转移分类数据
        </button>
      </div>
      <span style="font-size:12px;color:var(--text-muted)">直接编辑表格单元格后点击右上角「保存全部行内修改」即可批量生效</span>
    </div>

    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th style="width:36px"><input type="checkbox" :checked="flatRows.length > 0 && selectedCatIds.length === flatRows.length" @change="toggleSelectAll" /></th>
            <th style="width:60px">ID</th>
            <th style="width:74px">模型</th>
            <th style="width:82px">排序</th>
            <th style="min-width:220px">分类名称 & 影片数</th>
            <th style="width:145px">URL Slug</th>
            <th style="width:72px">显示</th>
            <th style="width:145px">列表模板</th>
            <th style="width:140px">详情模板</th>
            <th style="width:236px">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ node, isChild } in flatRows" :key="node.id" :class="{ 'tree-child-row': isChild }">
            <td><input v-model="selectedCatIds" type="checkbox" :value="node.id" /></td>
            <td><code>#{{ node.id }}</code></td>
            <td>
              <span class="tag" :class="node.model_type === 'article' ? 'purple' : node.model_type === 'actor' ? 'amber' : 'blue'">
                {{ node.model_type === 'article' ? '资讯' : node.model_type === 'actor' ? '明星' : '视频' }}
              </span>
            </td>
            <td><input v-model.number="node.sort_order" type="number" class="cell-input num" style="width:66px" /></td>
            <td>
              <div class="inline-row">
                <span v-if="isChild" class="tree-branch">├</span>
                <input v-model="node.name" class="cell-input" style="flex:1;min-width:105px" />
                <span class="tag blue num" title="含子分类聚合影片数">{{ node.item_count }}</span>
              </div>
            </td>
            <td><input v-model="node.slug" class="cell-input" /></td>
            <td>
              <BaseSwitch :model-value="node.is_visible" size="sm" @update:model-value="(val) => toggleVisibility(node, val)" />
            </td>
            <td><input v-model="node.tpl_list" class="cell-input" placeholder="默认列表模板" /></td>
            <td><input v-model="node.tpl_detail" class="cell-input" placeholder="默认详情模板" /></td>
            <td>
              <div class="ops nowrap">
                <button type="button" class="btn soft sm" @click="openEdit(node)"><Edit3 :size="12" /> 编辑</button>
                <button v-if="!isChild" type="button" class="btn secondary sm" @click="openCreate(node.id)"><FolderPlus :size="12" /> 子分类</button>
                <button type="button" class="btn danger sm icon-only" title="删除分类" @click="removeCategory(node.id)"><Trash2 :size="13" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!flatRows.length"><td colspan="10" class="empty-cell">暂无分类节点，点击「添加顶级分类」创建</td></tr>
        </tbody>
      </table>
    </div>

    <!-- Right Slide-Over Drawer: Full Category Detail Editor -->
    <BaseDrawer
      :open="drawerOpen"
      :title="catForm.id ? `编辑分类 #${catForm.id} — ${catForm.name}` : '新建分类'"
      subtitle="配置父子层级、外链跳转、独立模板、独立 SEO 及多维筛选词库 (FilterSchema)"
      size="lg"
      @close="drawerOpen = false"
    >
      <div class="form-section-title">基础属性与层级归属</div>
      <div class="form-grid">
        <label class="field">归属模型 (model_type)
          <select v-model="catForm.model_type">
            <option value="video">视频模型 (video)</option>
            <option value="article">资讯模型 (article)</option>
            <option value="actor">明星模型 (actor)</option>
          </select>
        </label>
        <label class="field">上级父分类 (parent_id)
          <select v-model.number="catForm.parent_id">
            <option :value="0">顶级分类（无上级）</option>
            <option v-for="p in topLevelCats.filter((x) => x.id !== catForm.id)" :key="p.id" :value="p.id">{{ p.name }} (#{{ p.id }})</option>
          </select>
        </label>
        <label class="field">分类名称 <input v-model="catForm.name" placeholder="如：科幻片" required /></label>
        <label class="field">英文 Slug <input v-model="catForm.slug" placeholder="如：scifi（留空自动生成）" /></label>
        <label class="field">排序权重（越小越靠前） <input v-model.number="catForm.sort_order" type="number" /></label>
        <label class="field">外链跳转 URL（填写后访问分类自动 302） <input v-model="catForm.jump_url" placeholder="选填，如 https://..." /></label>
        <label class="field">分类封面图 URL <input v-model="catForm.cover_url" placeholder="选填" /></label>
        <div style="display:flex;align-items:center;padding-top:18px">
          <BaseSwitch v-model="catForm.is_visible" label="前台启用显示该分类" />
        </div>
      </div>

      <div class="form-section-title">独立模板覆写（留空沿用主题默认模板）</div>
      <div class="form-grid cols-3">
        <label class="field">列表/片库模板 <input v-model="catForm.tpl_list" placeholder="pages/category.html" /></label>
        <label class="field">详情页模板 <input v-model="catForm.tpl_detail" placeholder="pages/detail.html" /></label>
        <label class="field">播放页模板 <input v-model="catForm.tpl_play" placeholder="pages/play.html" /></label>
      </div>

      <div class="form-section-title">独立分类 SEO 覆写（支持 {site_name} {category} 变量）</div>
      <div class="form-grid cols-3">
        <label class="field">SEO Title <input v-model="catForm.seo_title" /></label>
        <label class="field">SEO Keywords <input v-model="catForm.seo_keywords" /></label>
        <label class="field">SEO Description <input v-model="catForm.seo_description" /></label>
      </div>

      <div class="form-section-title">扩展筛选配置 (FilterSchema / type_extend，逗号分隔)</div>
      <div class="form-grid">
        <label class="field">扩展类型/剧情 (genres) <input v-model="catForm.ext_genres" placeholder="动作,喜剧,科幻,爱情,悬疑,恐怖" /></label>
        <label class="field">扩展地区 (regions) <input v-model="catForm.ext_regions" placeholder="中国大陆,美国,日本,韩国,香港,台湾" /></label>
        <label class="field">扩展语言 (languages) <input v-model="catForm.ext_languages" placeholder="国语,英语,日语,韩语,粤语" /></label>
        <label class="field">扩展年代 (years) <input v-model="catForm.ext_years" placeholder="2026,2025,2024,2023,2022,2021" /></label>
        <label class="field">扩展资源状态 (states) <input v-model="catForm.ext_states" placeholder="正片,预告片,花絮" /></label>
        <label class="field">扩展画质版本 (versions) <input v-model="catForm.ext_versions" placeholder="4K原盘,HD高清,蓝光,枪版" /></label>
      </div>

      <template #footer>
        <button type="button" class="btn secondary" @click="drawerOpen = false">取消</button>
        <button type="button" class="btn primary" @click="saveDetail">保存分类完整配置</button>
      </template>
    </BaseDrawer>

    <!-- Compact Modal: Transfer Category Data -->
    <BaseModal :open="showTransferModal" title="转移分类数据" @close="showTransferModal = false">
      <p style="margin-top:0;font-size:13px;color:var(--text-secondary)">
        将已勾选的 <strong>{{ selectedCatIds.length }}</strong> 个来源分类（ID：<code>{{ selectedCatIds.join(', ') }}</code>）下的全部影片批量转移至以下目标分类：
      </p>
      <label class="field">目标分类
        <select v-model.number="transferTargetCatId">
          <option v-for="c in categories" :key="c.id" :value="c.id">{{ c.parent_id ? '├ ' : '' }}{{ c.name }} (#{{ c.id }})</option>
        </select>
      </label>
      <template #footer>
        <button type="button" class="btn secondary" @click="showTransferModal = false">取消</button>
        <button type="button" class="btn primary" @click="confirmTransfer">确认转移全部影片</button>
      </template>
    </BaseModal>
  </section>
</template>
