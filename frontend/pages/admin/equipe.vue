<template>
  <AdminPage
    title="Equipe"
    subtitle="Quem administra o ADHP e o que cada pessoa pode fazer. Os acessos se somam, e tirar um vale na hora."
    area="staff"
    @ready="load"
  >
    <p v-if="feedback" role="status" class="study-card p-4 text-sm">{{ feedback }}</p>

    <section v-if="can('staff', 'write')" class="study-card p-5 space-y-3 text-sm">
      <h2 class="font-semibold text-lg">Dar acesso a alguém</h2>
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="find">
        <label class="flex-1 min-w-[200px]"
          >Nome ou e-mail da conta
          <input v-model="search" type="search" class="admin-field w-full" />
        </label>
        <button class="study-btn-secondary px-4 py-2" :disabled="search.trim().length < 2">Procurar</button>
      </form>
      <ul v-if="found" class="divide-y divide-slate-200">
        <li v-for="u in found" :key="u.id" class="py-2 flex flex-wrap justify-between items-center gap-3">
          <span class="break-all"><strong>{{ u.name }}</strong> <span class="text-slate-600">{{ u.email }}</span></span>
          <button type="button" class="underline text-sky-800" @click="edit(u)">Escolher acessos</button>
        </li>
        <li v-if="!found.length" class="py-2 text-slate-600">Nenhuma conta encontrada.</li>
      </ul>
    </section>

    <form v-if="target" ref="editor" tabindex="-1" class="study-card p-5 space-y-4 text-sm" @submit.prevent="save">
      <h2 class="font-semibold text-lg">Acessos de {{ target.name }}</h2>
      <div class="grid sm:grid-cols-2 lg:grid-cols-3 gap-3" role="group" :aria-label="`Acessos de ${target.name}`">
        <label
          v-for="(ability, key) in ABILITIES"
          :key="key"
          class="flex items-start gap-3 p-4 border border-[#dce1d9] rounded-lg cursor-pointer has-[:disabled]:opacity-50"
        >
          <input v-model="chosen" type="checkbox" :value="key" :disabled="leads(key) && !isOwner" class="mt-0.5 w-5 h-5 shrink-0" />
          <span><strong class="block">{{ ability.name }}</strong><span class="text-slate-600">{{ ability.can }}</span></span>
        </label>
      </div>
      <div class="flex gap-3">
        <button class="study-btn-primary px-4 py-2" :disabled="saving">Salvar acessos</button>
        <button type="button" class="study-btn-secondary px-4 py-2" @click="target = null">Cancelar</button>
      </div>
    </form>

    <ul v-if="team" class="space-y-3">
      <li v-for="m in team" :key="m.id" class="study-card p-5 flex flex-wrap items-center gap-4 text-sm">
        <div class="flex-1 min-w-[200px] space-y-1 break-words">
          <strong class="text-base">{{ m.name }}</strong>
          <p class="text-slate-600 break-all">{{ m.email }}</p>
          <p class="font-semibold">{{ abilityNames(m.abilities) }}</p>
          <p class="text-slate-600">Desde {{ new Date(m.since).toLocaleDateString('pt-BR') }}</p>
        </div>
        <div class="flex flex-wrap gap-4">
          <template v-if="can('staff', 'write') && m.id !== me?.id && (isOwner || !m.abilities.some(leads))">
            <button type="button" class="underline text-sky-800" @click="edit(m)">Mudar acessos</button>
            <button type="button" class="underline text-rose-700" @click="revoke(m)">Revogar tudo</button>
          </template>
          <NuxtLink class="underline text-sky-800" :to="historyOf(m)">Alterações ({{ m.changes }})</NuxtLink>
        </div>
      </li>
    </ul>
  </AdminPage>
</template>

<script setup lang="ts">
const { api, me, can, isOwner, errorOf, abilityNames } = useStaff();
const team = ref<any[] | null>(null), found = ref<any[] | null>(null), target = ref<any>(null), editor = ref<HTMLElement | null>(null);
const search = ref(''), chosen = ref<string[]>([]), feedback = ref(''), saving = ref(false);
const leads = (ability: string | number) => ability === 'owner' || ability === 'admin';
const historyOf = (m: any) => ({ path: '/admin/historico', query: { actor: m.id } });

const load = async () => {
  try {
    team.value = (await api('/team')).items;
  } catch (e) {
    feedback.value = errorOf(e);
  }
};
const find = async () => {
  try {
    found.value = (await api('/users', { query: { q: search.value.trim() } })).items.filter((u: any) => u.id !== me.value?.id);
  } catch (e) {
    feedback.value = errorOf(e);
  }
};
const edit = async (p: any) => {
  target.value = p;
  chosen.value = [...p.abilities];
  await nextTick();
  editor.value?.focus();
};
const set = async (p: any, abilities: string[]) => {
  saving.value = true;
  feedback.value = '';
  try {
    await api(`/team/${p.id}`, { method: 'PUT', body: { abilities } });
    target.value = found.value = null;
    search.value = '';
    feedback.value = abilities.length ? `Acessos de ${p.name} salvos.` : `${p.name} não tem mais acesso à administração.`;
    await load();
    return true;
  } catch (e) {
    feedback.value = errorOf(e);
  } finally {
    saving.value = false;
  }
  return false;
};
const save = () => (chosen.value.length ? set(target.value, chosen.value) : revoke(target.value));
// Depois de tirar o acesso, oferece ir às alterações da pessoa para desfazê-las.
const revoke = async (p: any) => {
  if (!window.confirm(`Tirar todos os acessos de ${p.name}? A conta continua, como discente.`)) return;
  const changes = team.value?.find((m) => m.id === p.id)?.changes;
  if ((await set(p, [])) && changes && window.confirm(`${p.name} fez alterações que podem ser desfeitas (${changes}). Ver agora?`))
    await navigateTo(historyOf(p));
};
</script>
