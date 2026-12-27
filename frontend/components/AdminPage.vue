<template>
  <div class="max-w-6xl mx-auto px-4 sm:px-6 lg:px-8 py-8 space-y-6 text-slate-800">
    <header class="space-y-4">
      <div class="space-y-1.5">
        <h1 class="text-xl sm:text-2xl font-semibold tracking-tight">{{ title }}</h1>
        <p class="text-sm text-slate-600 max-w-2xl leading-relaxed">{{ subtitle }}</p>
        <p v-if="me?.abilities.length" class="text-sm text-slate-600">
          Seus acessos: {{ abilityNames(me.abilities) }}
        </p>
      </div>
      <nav v-if="links.length" class="flex flex-wrap gap-2" aria-label="Administração">
        <NuxtLink
          v-for="link in links"
          :key="link.to"
          :to="link.to"
          :aria-current="route.path === link.to ? 'page' : undefined"
          class="px-4 py-2 text-sm"
          :class="route.path === link.to ? 'study-btn-primary' : 'study-btn-secondary'"
          >{{ link.label }}</NuxtLink
        >
      </nav>
    </header>
    <p v-if="!ready" role="status">Conferindo seu acesso…</p>
    <p v-else-if="!can(area)" role="alert" class="study-card p-6">
      Seu acesso não inclui esta página.
      <NuxtLink :to="dashboard" class="underline text-sky-800">Voltar ao painel</NuxtLink>
    </p>
    <slot v-else />
  </div>
</template>

<script setup lang="ts">
// Moldura da administração: links que a pessoa pode abrir e aviso quando a página não é dela.
const props = defineProps<{ title: string; subtitle: string; area: 'trilhas' | 'users' | 'staff' }>();
const emit = defineEmits<{ ready: [] }>();
const route = useRoute();
const { $authService } = useNuxtApp();
const { me, refresh, can, dashboard, abilityNames } = useStaff();
const ready = ref(false);
const links = computed(() =>
  [
    { to: '/dashboard_docente', label: 'Trilhas', show: can('trilhas') },
    { to: '/admin/contas', label: 'Contas', show: can('users') },
    { to: '/admin/equipe', label: 'Equipe', show: can('staff') },
    { to: '/admin/historico', label: 'Histórico', show: can('staff') },
  ].filter((link) => link.show)
);
useHead({ title: () => `${props.title} | ADHP`, meta: [{ name: 'robots', content: 'noindex, nofollow' }] });
onMounted(async () => {
  await refresh();
  if (!$authService.isAuthenticated()) {
    await navigateTo('/account/login');
    return;
  }
  ready.value = true;
  if (can(props.area)) emit('ready');
});
</script>
