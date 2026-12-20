<script setup lang="ts">
import { computed } from "vue";
import {
  buildFilenameMetadataCandidates,
  type FilenameMetadataCandidate,
} from "../../utils/filenameMetadata";

const props = defineProps<{
  ircFilename: string;
  currentAuthor: string;
  currentTitle: string;
}>();

const emit = defineEmits<{
  apply: [candidate: FilenameMetadataCandidate];
}>();

const candidates = computed(() =>
  buildFilenameMetadataCandidates(props.ircFilename, props.currentAuthor, props.currentTitle)
);
</script>

<template>
  <div
    v-if="candidates.length"
    class="mt-2 rounded-xl border border-dashed border-slate-300 dark:border-slate-700 bg-slate-50/70 dark:bg-slate-800/40"
  >
    <div class="px-3 pt-2 text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">
      Quick fill from filename
    </div>
    <div class="grid gap-1.5 p-2" :class="{ 'sm:grid-cols-2': candidates.length > 1 }">
      <button
        v-for="candidate in candidates"
        :key="candidate.id"
        type="button"
        class="rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-2 text-left transition-colors hover:border-blue-400 dark:hover:border-blue-500 hover:bg-blue-50/60 dark:hover:bg-blue-950/30"
        @click="emit('apply', candidate)"
      >
        <span class="flex items-center gap-1.5 text-xs font-medium text-slate-800 dark:text-slate-200">
          <span>{{ candidate.label }}</span>
          <span
            v-if="candidate.recommended"
            class="rounded-full bg-blue-100 dark:bg-blue-900/50 px-1.5 py-0.5 text-[9px] font-semibold uppercase tracking-wide text-blue-700 dark:text-blue-300"
          >best guess</span>
        </span>
        <span class="mt-1 block break-words text-[11px] leading-snug text-slate-500 dark:text-slate-400">
          <template v-if="candidate.author">
            <span class="font-medium text-slate-600 dark:text-slate-300">Author:</span> {{ candidate.author }}<br />
          </template>
          <span class="font-medium text-slate-600 dark:text-slate-300">Title:</span> {{ candidate.title }}
        </span>
      </button>
    </div>
  </div>
</template>
