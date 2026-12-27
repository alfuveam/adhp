// Painel de trilhas: quem só lê (auditor) não abre as páginas que alteram.
export default defineNuxtRouteMiddleware(async (to) => {
  if (!process.client) return;
  const { $authService } = useNuxtApp();
  const { refresh, can } = useStaff();
  await refresh();
  if (!$authService.isAuthenticated()) return navigateTo('/account/login');
  if (!can('trilhas', to.path.includes('/exercicio/') ? 'write' : 'read')) return navigateTo('/dashboard_discente');
});
