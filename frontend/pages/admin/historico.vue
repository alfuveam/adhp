<template>
  <AdminPage
    title="Histórico"
    subtitle="O que a equipe alterou, com o valor de antes e o de depois. Se algo mudou depois, desfazer não sobrescreve: a página avisa."
    area="staff"
    @ready="start"
  >
    <form class="study-card p-4 flex flex-wrap items-end gap-3 text-sm" @submit.prevent="search">
      <label
        >Pessoa
        <select v-model="actor" class="admin-field">
          <option value="">Todas</option>
          <option v-for="p in people" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select></label
      >
      <label>De <input v-model="from" type="date" :max="to || undefined" class="admin-field" /></label>
      <label>Até <input v-model="to" type="date" :min="from || undefined" class="admin-field" /></label>
      <button class="study-btn-primary px-4 py-2">Filtrar</button>
    </form>

    <div v-if="writes && data?.items.length" class="flex flex-wrap items-center gap-3 text-sm">
      <button type="button" class="study-btn-primary px-4 py-2" :disabled="!selected.length || running" @click="undoIds(selected)">
        Desfazer marcadas ({{ selected.length }})
      </button>
      <button v-if="shown.actor" type="button" class="study-btn-secondary px-4 py-2" :disabled="running" @click="undoAll">
        Desfazer tudo de {{ nameOf(shown.actor) }} no período
      </button>
      <span v-else class="text-slate-600">Para desfazer tudo, filtre por uma pessoa.</span>
      <label v-if="undoable.length" class="flex items-center gap-2"
        ><input type="checkbox" class="w-5 h-5" :checked="allSelected" @change="toggleAll" /> Marcar a página</label
      >
    </div>
    <div aria-live="polite" class="text-sm">
      <p v-if="running">Desfazendo…</p>
      <p v-else-if="feedback" class="study-card p-4">{{ feedback }}</p>
      <ul v-if="failed.length" class="mt-3 text-rose-700 space-y-1">
        <li v-for="f in failed" :key="f.id">{{ f.name }}: {{ codeText(f.code) }}</li>
      </ul>
    </div>

    <p v-if="data && !data.items.length" class="text-slate-600">Nenhuma alteração neste filtro.</p>
    <ul v-else-if="data" class="space-y-3">
      <li v-for="c in data.items" :key="c.id" class="study-card p-5 flex flex-wrap items-start gap-4 text-sm">
        <input v-if="writes && open(c)" v-model="selected" type="checkbox" :value="c.id" class="w-5 h-5 mt-0.5" :aria-label="`Marcar ${title(c)}`" />
        <div class="flex-1 min-w-[200px] space-y-1 break-words">
          <strong class="text-base">{{ title(c) }}</strong>
          <p class="text-slate-600">{{ c.actor_name }} · {{ time(c.created_at) }}</p>
          <details v-if="!c.entity.startsWith('ordem_')">
            <summary class="cursor-pointer text-sky-800">Antes e depois</summary>
            <dl class="mt-2 space-y-2">
              <div v-for="field in Object.keys(c.after).sort()" :key="field">
                <dt class="text-slate-600">{{ FIELDS[field] || field }}</dt>
                <dd class="whitespace-pre-wrap">
                  <del class="text-slate-500">{{ text(field, c.before[field]) }}</del> → <ins class="no-underline font-semibold">{{ text(field, c.after[field]) }}</ins>
                </dd>
              </div>
            </dl>
          </details>
        </div>
        <button v-if="writes && open(c)" type="button" class="underline text-sky-800" :disabled="running" @click="undoIds([c.id])">Desfazer</button>
        <span v-else-if="c.undone_at" class="text-slate-600">Desfeita por {{ c.undone_by_name || '—' }} em {{ time(c.undone_at) }}</span>
        <span v-else-if="!c.can_undo" class="text-slate-600">Não pode ser desfeita</span>
      </li>
    </ul>
    <AdminPager v-if="data" :page="page" :total="data.total" :limit="data.limit" @go="go" />
  </AdminPage>
</template>

<script setup lang="ts">
const ACTIONS: Record<string, string> = {
  'access.set': 'Acessos alterados', 'user.block': 'Conta bloqueada', 'user.unblock': 'Conta desbloqueada',
  'trilha.create': 'Trilha criada', 'trilha.update': 'Trilha editada', 'trilha.delete': 'Trilha excluída',
  'lista.create': 'Lista criada', 'lista.update': 'Lista renomeada', 'lista.delete': 'Lista excluída', 'lista.order': 'Ordem das listas alterada',
  'exercicio.create': 'Exercício criado', 'exercicio.update': 'Exercício editado', 'exercicio.delete': 'Exercício excluído',
  'exercicio.order': 'Ordem dos exercícios alterada', 'feedback.delete': 'Feedback excluído',
  undo: 'Alteração desfeita', redo: 'Alteração refeita',
};
const FIELDS: Record<string, string> = {
  abilities: 'Acessos', is_blocked: 'Bloqueada', block_reason: 'Motivo', name: 'Nome', tipo_da_linguagem: 'Linguagem', archived: 'Excluída',
  titulo: 'Título', codigo_base: 'Código inicial', codigo_teste: 'Testes', feedbacks: 'Feedbacks',
};
const { api, can, codeText, errorOf, abilityNames } = useStaff();
const route = useRoute();
const actor = ref(String(route.query.actor || '')), from = ref(''), to = ref(''), page = ref(1);
const data = ref<any>(null), team = ref<any[]>([]), selected = ref<number[]>([]), running = ref(false), feedback = ref(''), failed = ref<any[]>([]);
// Os filtros da lista na tela: "desfazer tudo" vale para o que foi listado, não para um campo mudado depois.
const shown = ref<Record<string, string>>({});
const filters = () => {
  const out: Record<string, string> = {};
  if (actor.value) out.actor = actor.value;
  if (from.value) out.from = new Date(`${from.value}T00:00:00`).toISOString();
  if (to.value) {
    const end = new Date(`${to.value}T00:00:00`);
    end.setDate(end.getDate() + 1);
    out.to = end.toISOString();
  }
  return out;
};
const load = async () => {
  try {
    data.value = await api('/history', { query: { ...shown.value, page: page.value } });
    selected.value = [];
  } catch (e) {
    feedback.value = errorOf(e);
  }
};
const search = () => {
  shown.value = filters();
  page.value = 1;
  feedback.value = '';
  failed.value = [];
  return load();
};
const go = (p: number) => {
  page.value = p;
  return load();
};
const start = async () => {
  await search();
  try {
    team.value = (await api('/team')).items;
  } catch {
    // o filtro segue com os nomes da lista
  }
};
// Quem saiu da equipe continua no filtro: vem dos nomes da lista.
const people = computed(() => {
  const all = new Map<string, string>(team.value.map((p) => [p.id, p.name]));
  for (const c of data.value?.items || []) if (c.actor_id) all.set(c.actor_id, c.actor_name);
  if (actor.value && !all.has(actor.value)) all.set(actor.value, actor.value.slice(0, 8));
  return [...all].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name));
});
const nameOf = (id: string) => people.value.find((p) => p.id === id)?.name || '';
const writes = computed(() => can('staff', 'write'));
const open = (c: any) => c.can_undo && !c.undone_at;
const undoable = computed<any[]>(() => (data.value?.items || []).filter(open));
const allSelected = computed(() => undoable.value.length > 0 && selected.value.length === undoable.value.length);
const toggleAll = () => {
  selected.value = allSelected.value ? [] : undoable.value.map((c) => c.id);
};
const time = (v: string) => new Date(v).toLocaleString('pt-BR', { dateStyle: 'short', timeStyle: 'short' });
const title = (c: any) => [ACTIONS[c.action] || c.action, c.label].filter(Boolean).join(' · ');
const text = (field: string, v: any): string => {
  if (field === 'abilities') return abilityNames(v) || '—';
  if (field === 'tipo_da_linguagem') return v === 2 ? 'Python' : 'Go';
  if (field === 'feedbacks') return (v || []).map((f: any) => f.descricao).join('; ') || '—';
  if (v === null || v === undefined || v === '') return '—';
  return typeof v === 'boolean' ? (v ? 'Sim' : 'Não') : String(v);
};
const run = async (body: Record<string, any>) => {
  running.value = true;
  feedback.value = '';
  const names = new Map((data.value?.items || []).map((c: any) => [c.id, title(c)]));
  const errors = new Map<number, any>();
  let undone = 0, message = '';
  try {
    // O servidor desfaz até 300 por vez e avisa se sobrou.
    for (let more = true; more; ) {
      const r = await api('/history/undo', { method: 'POST', body });
      undone += r.undone;
      for (const f of r.failed) errors.set(f.id, { ...f, name: names.get(f.id) || `Alteração ${f.id}` });
      more = r.more && r.undone > 0;
    }
  } catch (e) {
    message = errorOf(e);
  } finally {
    running.value = false;
  }
  failed.value = [...errors.values()];
  await load();
  const result = `Desfeitas: ${undone}.${errors.size ? ` Não desfeitas: ${errors.size}.` : ''}`;
  feedback.value = [undone || !message ? result : '', message].filter(Boolean).join(' ');
};
const undoIds = (ids: number[]) =>
  window.confirm(ids.length > 1 ? `Desfazer as ${ids.length} alterações marcadas?` : 'Desfazer esta alteração?') && run({ ids: [...ids] });
const undoAll = () =>
  window.confirm(`Desfazer tudo o que ${nameOf(shown.value.actor)} alterou no período filtrado?`) && run({ ...shown.value });
</script>
