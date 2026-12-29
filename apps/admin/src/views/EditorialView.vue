<script setup lang="ts">
import { reactive, ref } from 'vue';
import { Edit3, ExternalLink, Plus, Sparkles, Trash2 } from 'lucide-vue-next';
import { adminApi, type ArticleItem, type TopicItem } from '../api/client';
import {
  activeTab,
  actorProfiles,
  articles,
  confirmAction,
  refreshAll,
  toastError,
  toastSuccess,
  topics,
} from '../stores/adminStore';
import BaseDrawer from '../components/ui/BaseDrawer.vue';

// --- Topics (Create & Edit Drawer) ---
const topicDrawer = ref(false);
const topicForm = reactive({ id: 0, title: '', slug: '', sub_title: '', cover_url: '', description: '', video_ids_csv: '', is_visible: true });

function openCreateTopic() {
  Object.assign(topicForm, { id: 0, title: '', slug: '', sub_title: '', cover_url: '', description: '', video_ids_csv: '', is_visible: true });
  topicDrawer.value = true;
}

function openEditTopic(t: TopicItem) {
  Object.assign(topicForm, {
    id: t.id,
    title: t.title,
    slug: t.slug,
    sub_title: t.sub_title || '',
    cover_url: t.cover_url || '',
    description: t.description || '',
    video_ids_csv: (t.video_ids ?? []).join(', '),
    is_visible: t.is_visible ?? true,
  });
  topicDrawer.value = true;
}

async function saveTopic() {
  try {
    let topicId = topicForm.id;
    const payload = {
      title: topicForm.title,
      slug: topicForm.slug,
      sub_title: topicForm.sub_title,
      cover_url: topicForm.cover_url,
      description: topicForm.description,
      is_visible: topicForm.is_visible,
    };
    if (topicId === 0) {
      const created = await adminApi.createTopic(payload);
      topicId = created.id;
    } else {
      await adminApi.updateTopic(topicId, payload);
    }
    const ids = topicForm.video_ids_csv.split(/[,，\s]+/).map((s) => Number(s.trim())).filter((n) => n > 0);
    await adminApi.setTopicVideos(topicId, ids);
    topicDrawer.value = false;
    toastSuccess(topicForm.id === 0 ? '专题影单已创建' : '专题影单与关联片单已更新');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function removeTopic(id: number) {
  if (!(await confirmAction({ title: '删除专题影单', message: '确认永久删除该专题影单及其关联关系？', danger: true }))) return;
  try {
    await adminApi.deleteTopic(id);
    toastSuccess('专题已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Actors ---
const actorDrawer = ref(false);
const scrapeActorName = ref('');
const tmdbApiKey = ref('');
const actorForm = reactive({ name: '', english_name: '', letter: '', gender: '', region: '中国', profession: '演员', avatar_url: '', birthday: '', biography: '' });
async function scrapeActor() {
  if (!scrapeActorName.value.trim()) return toastError('请输入要刮削的明星或导演姓名');
  try {
    const saved = await adminApi.scrapeActorTMDB(scrapeActorName.value.trim(), tmdbApiKey.value);
    scrapeActorName.value = '';
    toastSuccess(`TMDB 明星刮削成功：${saved.name}`);
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function saveActor() {
  try {
    await adminApi.upsertActor({ ...actorForm });
    Object.assign(actorForm, { name: '', english_name: '', letter: '', gender: '', region: '中国', profession: '演员', avatar_url: '', birthday: '', biography: '' });
    actorDrawer.value = false;
    toastSuccess('明星档案已保存');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
async function removeActor(id: number) {
  try {
    await adminApi.deleteActor(id);
    toastSuccess('明星档案已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

// --- Articles (Create & Edit Drawer) ---
const articleDrawer = ref(false);
const articleForm = reactive({ id: 0, title: '', slug: '', category: '影视资讯', cover_url: '', summary: '', content_html: '', author: '编辑部', related_video_id: 0, status: 1 });

function openCreateArticle() {
  Object.assign(articleForm, { id: 0, title: '', slug: '', category: '影视资讯', cover_url: '', summary: '', content_html: '', author: '编辑部', related_video_id: 0, status: 1 });
  articleDrawer.value = true;
}

function openEditArticle(a: ArticleItem) {
  Object.assign(articleForm, {
    id: a.id,
    title: a.title,
    slug: a.slug,
    category: a.category || '影视资讯',
    cover_url: a.cover_url || '',
    summary: a.summary || '',
    content_html: a.content_html || '',
    author: a.author || '编辑部',
    related_video_id: a.related_video_id ?? 0,
    status: a.status ?? 1,
  });
  articleDrawer.value = true;
}

async function saveArticle() {
  try {
    const payload: Partial<ArticleItem> = {
      title: articleForm.title,
      slug: articleForm.slug,
      category: articleForm.category,
      cover_url: articleForm.cover_url,
      summary: articleForm.summary,
      content_html: articleForm.content_html,
      author: articleForm.author,
      related_video_id: articleForm.related_video_id > 0 ? articleForm.related_video_id : null,
      status: articleForm.status,
    };
    if (articleForm.id === 0) {
      await adminApi.createArticle(payload);
      toastSuccess('影视资讯已发布并自动纳入 Sitemap');
    } else {
      await adminApi.updateArticle(articleForm.id, payload);
      toastSuccess('影视资讯文章已更新保存');
    }
    articleDrawer.value = false;
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}

async function removeArticle(id: number) {
  if (!(await confirmAction({ title: '删除资讯文章', message: '确认删除该影视资讯文章？', danger: true }))) return;
  try {
    await adminApi.deleteArticle(id);
    toastSuccess('文章已删除');
    await refreshAll();
  } catch (err) {
    toastError(err);
  }
}
</script>

<template>
  <!-- 1. Topics -->
  <section v-if="activeTab === 'topics'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>专题影单管理</h1>
        <p>策划编辑精选合集（如“高分硬核科幻 Top10”），前台自动渲染于 <code>/topics</code>。</p>
      </div>
      <button type="button" class="btn primary" @click="openCreateTopic"><Plus :size="15" /> 新建专题影单</button>
    </div>

    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th>ID</th><th>专题标题与副标题</th><th>前台地址</th><th>关联影片数</th><th style="width:140px">操作</th></tr></thead>
        <tbody>
          <tr v-for="t in topics" :key="t.id">
            <td><code>#{{ t.id }}</code></td>
            <td><strong>{{ t.title }}</strong><div style="font-size:12px;color:var(--text-muted)">{{ t.sub_title }}</div></td>
            <td><a :href="`/topic/${t.slug}`" target="_blank" class="inline-row"><code>/topic/{{ t.slug }}</code> <ExternalLink :size="12" /></a></td>
            <td class="num"><span class="tag blue">{{ t.video_count }} 部</span></td>
            <td>
              <div class="ops nowrap">
                <button type="button" class="btn soft sm" @click="openEditTopic(t)"><Edit3 :size="12" /> 编辑</button>
                <button type="button" class="btn danger sm icon-only" @click="removeTopic(t.id)"><Trash2 :size="12" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!topics.length"><td colspan="5" class="empty-cell">尚未创建专题影单</td></tr>
        </tbody>
      </table>
    </div>

    <BaseDrawer :open="topicDrawer" :title="topicForm.id ? `编辑专题 #${topicForm.id}` : '新建专题影单'" subtitle="配置专题封面、文案与关联影片 ID 列表" size="md" @close="topicDrawer = false">
      <div class="form-grid">
        <label class="field">专题标题 <input v-model="topicForm.title" required placeholder="如：豆瓣高分硬核科幻 Top10" /></label>
        <label class="field">URL Slug <input v-model="topicForm.slug" placeholder="如：scifi-top10" /></label>
        <label class="field">副标题 <input v-model="topicForm.sub_title" placeholder="一句话推荐语" /></label>
        <label class="field">封面图 URL <input v-model="topicForm.cover_url" placeholder="https://..." /></label>
        <label class="field">关联影片 ID（逗号分隔） <input v-model="topicForm.video_ids_csv" placeholder="如：1, 2, 3" /></label>
      </div>
      <label class="field" style="margin-top:12px">专题简介 <textarea v-model="topicForm.description" rows="4" /></label>
      <template #footer>
        <button type="button" class="btn secondary" @click="topicDrawer = false">取消</button>
        <button type="button" class="btn primary" @click="saveTopic">{{ topicForm.id ? '保存修改' : '创建专题' }}</button>
      </template>
    </BaseDrawer>
  </section>

  <!-- 2. Actors -->
  <section v-else-if="activeTab === 'actors'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>明星档案库与 TMDB 人物刮削</h1>
        <p>独立管理演员/导演真实肖像与中文生平，支持前台 <code>/actors</code> 多维检索与内链。</p>
      </div>
      <button type="button" class="btn primary" @click="actorDrawer = true"><Plus :size="15" /> 手动录入明星</button>
    </div>

    <div class="toolbar">
      <div class="toolbar-group" style="flex:1">
        <input v-model="scrapeActorName" placeholder="输入明星或导演姓名（如：克里斯托弗·诺兰、梁朝伟）" style="flex:1;min-width:220px" />
        <input v-model="tmdbApiKey" placeholder="TMDB API Key（留空读取全局配置）" style="width:240px" />
      </div>
      <button type="button" class="btn soft" @click="scrapeActor"><Sparkles :size="14" /> TMDB 一键刮削入库</button>
    </div>

    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th style="width:52px">肖像</th><th>姓名 / 外文名</th><th>职业 / 地区</th><th>首字母</th><th>人气 / 收藏</th><th style="width:90px">操作</th></tr></thead>
        <tbody>
          <tr v-for="a in actorProfiles" :key="a.id">
            <td><img v-if="a.avatar_url" class="thumb-poster" :src="a.avatar_url" :alt="a.name" /></td>
            <td><a :href="`/actor/${encodeURIComponent(a.name)}`" target="_blank"><strong>{{ a.name }}</strong></a><div style="font-size:12px;color:var(--text-muted)">{{ a.english_name }}</div></td>
            <td><span class="tag">{{ a.profession }}</span> · {{ a.region || '-' }}</td>
            <td><code>{{ a.letter || '-' }}</code></td>
            <td class="num">{{ a.hits }} / {{ a.favorites_count }}</td>
            <td><button type="button" class="btn danger sm icon-only" @click="removeActor(a.id)"><Trash2 :size="12" /></button></td>
          </tr>
          <tr v-if="!actorProfiles.length"><td colspan="6" class="empty-cell">暂无独立明星档案（前台仍自动聚合影片演员表）</td></tr>
        </tbody>
      </table>
    </div>

    <BaseDrawer :open="actorDrawer" title="录入 / 更新明星档案" size="md" @close="actorDrawer = false">
      <div class="form-grid">
        <label class="field">姓名 <input v-model="actorForm.name" required /></label>
        <label class="field">外文名 <input v-model="actorForm.english_name" /></label>
        <label class="field">职业 <input v-model="actorForm.profession" placeholder="演员 / 导演" /></label>
        <label class="field">地区 <input v-model="actorForm.region" placeholder="中国 / 美国 / 日本" /></label>
        <label class="field">首字母 A-Z <input v-model="actorForm.letter" maxlength="1" /></label>
        <label class="field">头像 URL <input v-model="actorForm.avatar_url" /></label>
      </div>
      <label class="field" style="margin-top:12px">个人生平简介 <textarea v-model="actorForm.biography" rows="4" /></label>
      <template #footer>
        <button type="button" class="btn secondary" @click="actorDrawer = false">取消</button>
        <button type="button" class="btn primary" @click="saveActor">保存明星档案</button>
      </template>
    </BaseDrawer>
  </section>

  <!-- 3. Articles -->
  <section v-else-if="activeTab === 'articles'">
    <div class="page-head">
      <div class="page-title-wrap">
        <h1>影视资讯与深度影评</h1>
        <p>独立长尾 SEO 流量引擎，支持关联站内影片与 Schema.org NewsArticle 结构化数据。</p>
      </div>
      <button type="button" class="btn primary" @click="openCreateArticle"><Plus :size="15" /> 发布资讯文章</button>
    </div>

    <div class="table-wrap">
      <table class="data-table">
        <thead><tr><th>ID</th><th>文章标题</th><th>分类</th><th>作者</th><th>阅读数</th><th style="width:140px">操作</th></tr></thead>
        <tbody>
          <tr v-for="a in articles" :key="a.id">
            <td><code>#{{ a.id }}</code></td>
            <td><a :href="`/news/${a.slug}`" target="_blank"><strong>{{ a.title }}</strong></a></td>
            <td><span class="tag blue">{{ a.category }}</span></td>
            <td>{{ a.author }}</td>
            <td class="num">{{ a.hits }}</td>
            <td>
              <div class="ops nowrap">
                <button type="button" class="btn soft sm" @click="openEditArticle(a)"><Edit3 :size="12" /> 编辑</button>
                <button type="button" class="btn danger sm icon-only" @click="removeArticle(a.id)"><Trash2 :size="12" /></button>
              </div>
            </td>
          </tr>
          <tr v-if="!articles.length"><td colspan="6" class="empty-cell">暂无影视资讯文章</td></tr>
        </tbody>
      </table>
    </div>

    <BaseDrawer :open="articleDrawer" :title="articleForm.id ? `编辑资讯 #${articleForm.id}` : '发布影视资讯文章'" subtitle="发布后自动写入 /news 并加入 Sitemap 索引" size="lg" @close="articleDrawer = false">
      <div class="form-grid">
        <label class="field">文章标题 <input v-model="articleForm.title" required /></label>
        <label class="field">URL Slug（留空自动生成） <input v-model="articleForm.slug" /></label>
        <label class="field">分类 <input v-model="articleForm.category" /></label>
        <label class="field">作者 <input v-model="articleForm.author" /></label>
        <label class="field">封面图 URL <input v-model="articleForm.cover_url" /></label>
        <label class="field">关联影片 ID（选填） <input v-model.number="articleForm.related_video_id" type="number" min="0" /></label>
      </div>
      <label class="field" style="margin-top:12px">导语摘要 <input v-model="articleForm.summary" /></label>
      <label class="field" style="margin-top:12px">正文 HTML <textarea v-model="articleForm.content_html" rows="8" placeholder="<p>正文内容...</p>" /></label>
      <template #footer>
        <button type="button" class="btn secondary" @click="articleDrawer = false">取消</button>
        <button type="button" class="btn primary" @click="saveArticle">{{ articleForm.id ? '保存修改' : '立即发布' }}</button>
      </template>
    </BaseDrawer>
  </section>
</template>
