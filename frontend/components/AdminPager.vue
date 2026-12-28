<template>
  <div v-if="total > limit" class="flex items-center justify-end gap-3 text-sm">
    <button type="button" class="study-btn-secondary px-3 py-2" :disabled="page <= 1" @click="$emit('go', page - 1)">Anterior</button>
    <span>{{ page }} de {{ Math.ceil(total / limit) }}</span>
    <button type="button" class="study-btn-secondary px-3 py-2" :disabled="page * limit >= total" @click="$emit('go', page + 1)">Próxima</button>
  </div>
</template>

<script setup lang="ts">
defineProps<{ page: number; total: number; limit: number }>();
defineEmits<{ go: [page: number] }>();
</script>
