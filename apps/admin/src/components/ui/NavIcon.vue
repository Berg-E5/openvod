<script setup lang="ts">
import {
  Activity,
  CloudDownload,
  Crown,
  Film,
  FolderTree,
  GitMerge,
  HardDriveUpload,
  LayoutDashboard,
  Megaphone,
  MessageSquare,
  MessageSquareText,
  MessageSquareWarning,
  Newspaper,
  Palette,
  PlayCircle,
  Puzzle,
  Receipt,
  SearchCheck,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Store,
  Ticket,
  Users,
  UserSquare2,
} from 'lucide-vue-next';
import type { Component } from 'vue';

const ICON_MAP: Record<string, Component> = {
  Activity,
  CloudDownload,
  Crown,
  Film,
  FolderTree,
  GitMerge,
  HardDriveUpload,
  LayoutDashboard,
  Megaphone,
  MessageSquare,
  MessageSquareCheck: MessageSquareText,
  MessageSquareText,
  MessageSquareWarning,
  Newspaper,
  Palette,
  PlayCircle,
  Puzzle,
  Receipt,
  SearchCheck,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Store,
  Ticket,
  Users,
  UserSquare2,
};

defineProps<{
  name: string;
  size?: number;
}>();
</script>

<template>
  <component :is="ICON_MAP[name] || LayoutDashboard" :size="size || 16" :stroke-width="1.85" />
</template>
