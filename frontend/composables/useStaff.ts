// Acessos da equipe. Só esconde o que não vale para a pessoa: o backend confere em toda rota.
export type Area = 'trilhas' | 'users' | 'staff';
type Level = 'none' | 'read' | 'write';
interface Me {
  id: string;
  abilities: string[];
  areas: Record<Area, Level>;
}

export const ABILITIES: Record<string, { name: string; can: string }> = {
  owner: { name: 'Dono', can: 'Tudo, inclusive nomear e revogar donos e administradores.' },
  admin: { name: 'Administrador', can: 'Tudo, menos mexer em donos e administradores.' },
  docente: { name: 'Docente', can: 'Trilhas, listas, exercícios e feedbacks.' },
  moderation: { name: 'Moderação e suporte', can: 'Contas: procurar, bloquear e desbloquear.' },
  auditor: { name: 'Auditor', can: 'Ver tudo e o histórico, sem alterar nada.' },
};

const ERRORS: Record<string, string> = {
  forbidden: 'Seu acesso não permite fazer isso.',
  admin_self: 'Ninguém muda ou bloqueia a própria conta. Peça a outra pessoa da equipe.',
  not_found: 'Não encontrado. Talvez já tenha sido removido.',
  invalid_request: 'Confira os dados informados.',
  change_conflict: 'Outra alteração foi feita depois. Nada foi sobrescrito.',
  change_already_undone: 'Já tinha sido desfeita.',
  change_not_undoable: 'Esta alteração não pode ser desfeita.',
};

export const useStaff = () => {
  const { $authService } = useNuxtApp();
  const base = useRuntimeConfig().public.BACKEND_API_URL;
  const me = useState<Me | null>('staffMe', () => null);

  const api = <T = any>(path: string, options: Record<string, any> = {}): Promise<T> =>
    $fetch(`${base}/v1/admin${path}`, {
      ...options,
      headers: { Authorization: `Bearer ${$authService.getToken()}` },
    }) as Promise<T>;

  // Lê do servidor o que a pessoa pode abrir agora; um acesso revogado some na próxima página.
  const refresh = async () => {
    if (!$authService.isAuthenticated()) {
      me.value = null;
      return;
    }
    try {
      me.value = await api<Me>('/access/me');
    } catch (e: any) {
      me.value = null;
      if (e?.status === 401) await $authService.logout(); // conta bloqueada ou removida
    }
  };

  const can = (area: Area, need: 'read' | 'write' = 'read') => {
    const have = me.value?.areas[area] || 'none';
    return have === 'write' || have === need;
  };
  const dashboard = computed(() => (can('trilhas') ? '/dashboard_docente' : '/dashboard_discente'));
  const adminHome = computed(() => (can('staff') ? '/admin/equipe' : can('users') ? '/admin/contas' : ''));
  const isOwner = computed(() => !!me.value?.abilities.includes('owner'));
  const codeText = (code?: string) => ERRORS[code || ''] || 'Não foi possível concluir. Tente de novo.';
  const errorOf = (e: any) => codeText(e?.data?.error);
  const abilityNames = (list?: string[]) => (list || []).map((a) => ABILITIES[a]?.name || a).join(', ');
  return { api, me, refresh, can, dashboard, adminHome, isOwner, codeText, errorOf, abilityNames };
};
