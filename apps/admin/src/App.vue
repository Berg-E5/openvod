<script setup lang="ts">
import { defineAsyncComponent, onMounted } from 'vue';
import { activeTab, bootAdmin, booting, currentUser, setupStatus } from './stores/adminStore';
import AdminShell from './components/layout/AdminShell.vue';
import AuthViews from './views/AuthViews.vue';

// Domain-level async code splitting to keep initial Admin Console bundle lean
const DashboardView = defineAsyncComponent(() => import('./views/DashboardView.vue'));
const VideosView = defineAsyncComponent(() => import('./views/VideosView.vue'));
const CategoriesView = defineAsyncComponent(() => import('./views/CategoriesView.vue'));
const CollectorView = defineAsyncComponent(() => import('./views/CollectorView.vue'));
const MediaAndSourcesView = defineAsyncComponent(() => import('./views/MediaAndSourcesView.vue'));
const CommerceView = defineAsyncComponent(() => import('./views/CommerceView.vue'));
const EditorialView = defineAsyncComponent(() => import('./views/EditorialView.vue'));
const CommunityAndOpsView = defineAsyncComponent(() => import('./views/CommunityAndOpsView.vue'));
const EcosystemView = defineAsyncComponent(() => import('./views/EcosystemView.vue'));

onMounted(bootAdmin);
</script>

<template>
  <div v-if="booting" class="boot-screen">
    <div class="boot-spinner" />
    <span>正在加载 OpenVOD 控制台...</span>
  </div>

  <AuthViews v-else-if="!setupStatus.installed || !currentUser" />

  <AdminShell v-else>
    <DashboardView v-if="activeTab === 'dashboard'" />
    <VideosView v-else-if="activeTab === 'videos'" />
    <CategoriesView v-else-if="activeTab === 'categories'" />
    <CollectorView v-else-if="activeTab === 'collector'" />
    <MediaAndSourcesView v-else-if="['media', 'sources', 'duplicates', 'insights'].includes(activeTab)" />
    <CommerceView v-else-if="['users', 'groups', 'orders', 'cards', 'ads'].includes(activeTab)" />
    <EditorialView v-else-if="['topics', 'actors', 'articles'].includes(activeTab)" />
    <CommunityAndOpsView v-else-if="['feedback', 'comments', 'seo_ops', 'operations'].includes(activeTab)" />
    <EcosystemView v-else-if="['store', 'plugins', 'themes', 'security'].includes(activeTab)" />
  </AdminShell>
</template>

<style scoped>
.boot-screen {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  color: var(--text-muted);
  font-size: 13.5px;
}
.boot-spinner {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  border: 2.5px solid var(--border-color);
  border-top-color: var(--brand);
  animation: boot-spin 0.8s linear infinite;
}
@keyframes boot-spin {
  to { transform: rotate(360deg); }
}
</style>
