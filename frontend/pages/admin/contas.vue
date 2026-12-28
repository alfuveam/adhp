<template>
  <AdminPage
    title="Contas"
    subtitle="Procure uma conta por nome ou e-mail. Quem é bloqueado sai na hora e não entra de novo; o progresso fica guardado."
    area="users"
    @ready="load"
  >
    <form class="study-card p-4 flex flex-wrap items-end gap-3 text-sm" @submit.prevent="search">
      <label class="flex-1 min-w-[200px]"
        >Nome ou e-mail
        <input v-model="q" type="search" class="admin-field w-full" />
      </label>
      <button class="study-btn-primary px-4 py-2">Procurar</button>
    </form>
    <p v-if="feedback" role="status" class="study-card p-4 text-sm">{{ feedback }}</p>

    <form v-if="target" ref="editor" tabindex="-1" class="study-card p-5 space-y-4 text-sm" @submit.prevent="block(target, true)">
      <h2 class="font-semibold text-lg">Bloquear {{ target.name }}</h2>
      <label class="block"
        >Motivo (só a equipe vê)
        <input v-model="reason" maxlength="500" class="admin-field w-full" />
      </label>
      <div class="flex gap-3">
        <button class="study-btn-primary px-4 py-2" :disabled="saving">Bloquear conta</button>
        <button type="button" class="study-btn-secondary px-4 py-2" @click="target = null">Cancelar</button>
      </div>
    </form>

    <p v-if="data && !data.items.length" class="text-slate-600">Nenhuma conta encontrada.</p>
    <ul v-else-if="data" class="space-y-3">
      <li v-for="u in data.items" :key="u.id" class="study-card p-5 flex flex-wrap items-center gap-4 text-sm">
        <div class="flex-1 min-w-[200px] space-y-1 break-words">
          <strong class="text-base">{{ u.name }}</strong>
          <p class="text-slate-600 break-all">{{ u.email }}</p>
          <p class="text-slate-600">{{ abilityNames(u.abilities) || 'Discente' }}</p>
          <p v-if="u.is_blocked" class="text-rose-700 font-semibold">
            Bloqueada{{ u.block_reason ? `: ${u.block_reason}` : '' }}
          </p>
        </div>
        <template v-if="can('users', 'write') && mayTouch(u)">
          <button v-if="u.is_blocked" type="button" class="study-btn-secondary px-4 py-2" :disabled="saving" @click="block(u, false)">
            Desbloquear
          </button>
          <button v-else type="button" class="study-btn-secondary px-4 py-2" @click="edit(u)">Bloquear</button>
        </template>
      </li>
    </ul>
    <AdminPager v-if="data" :page="page" :total="data.total" :limit="data.limit" @go="go" />
  </AdminPage>
</template>

<script setup lang="ts">
const { api, me, can, isOwner, errorOf, abilityNames } = useStaff();
const q = ref(''), shown = ref(''), page = ref(1), reason = ref(''), feedback = ref(''), saving = ref(false);
const data = ref<any>(null), target = ref<any>(null), editor = ref<HTMLElement | null>(null);

const load = async () => {
  try {
    data.value = await api('/users', { query: { q: shown.value, page: page.value } });
  } catch (e) {
    feedback.value = errorOf(e);
  }
};
const search = () => {
  shown.value = q.value.trim();
  page.value = 1;
  feedback.value = '';
  return load();
};
const go = (p: number) => {
  page.value = p;
  return load();
};
// Contas da equipe só para quem cuida da equipe; donos e administradores só para donos.
const mayTouch = (u: any) =>
  u.id !== me.value?.id &&
  (!u.abilities.length ||
    isOwner.value ||
    (can('staff', 'write') && !u.abilities.some((a: string) => a === 'owner' || a === 'admin')));
const edit = async (u: any) => {
  target.value = u;
  reason.value = '';
  await nextTick();
  editor.value?.focus();
};
const block = async (u: any, blocked: boolean) => {
  saving.value = true;
  try {
    await api(`/users/${u.id}/block`, { method: 'PUT', body: { blocked, reason: blocked ? reason.value.trim() : '' } });
    target.value = null;
    feedback.value = blocked ? `${u.name} está com a conta bloqueada.` : `${u.name} pode entrar de novo.`;
    await load();
  } catch (e) {
    feedback.value = errorOf(e);
  } finally {
    saving.value = false;
  }
};
</script>
