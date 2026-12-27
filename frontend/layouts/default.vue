<template>
  <div class="site-shell">
    <a class="skip-link" href="#conteudo">Pular para o conteúdo</a>
    <header class="site-header">
      <div class="site-nav">
        <NuxtLink to="/" class="site-brand" aria-label="ADHP — início">
          <img src="/icon.svg" alt="" width="38" height="38" />
          <span
            >ADHP<span class="brand-dot">.</span
            ><small>Um espaço para aprender programação</small></span
          >
        </NuxtLink>
        <nav aria-label="Navegação principal" class="site-links">
          <NuxtLink to="/#metodologia">Como funciona</NuxtLink>
          <NuxtLink to="/#trilhas">Exercícios</NuxtLink>
          <template v-if="!isAuthenticated">
            <NuxtLink to="/account/login">Entrar</NuxtLink>
            <NuxtLink to="/account/createaccount" class="button">Criar conta</NuxtLink>
          </template>
          <template v-else>
            <NuxtLink v-if="adminHome" :to="adminHome">Administração</NuxtLink>
            <NuxtLink :to="dashboard" class="button">{{ can('trilhas') ? 'Trilhas' : 'Meus estudos' }}</NuxtLink>
            <button class="nav-logout" @click="logout">Sair</button>
          </template>
        </nav>
      </div>
    </header>
    <EmailConfirmBanner :authenticated="isAuthenticated" />
    <main id="conteudo" class="site-main"><slot /></main>
    <footer class="site-footer">
      <div>
        <span>ADHP · Ambiente para o Desenvolvimento de Habilidades em Programação</span>
      </div>
      <NuxtLink to="/sitemap">Mapa do site</NuxtLink>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, onMounted } from 'vue';

const isAuthenticated = ref(false);
const route = useRoute();
const { $authService } = useNuxtApp();
const { me, refresh, can, dashboard, adminHome } = useStaff();

const logout = () => {
  $authService.logout();
  isAuthenticated.value = false;
  me.value = null;
  navigateTo("/account/login");
};

const checkIsAuthenticated = async () => {
  if ($authService.isAuthenticated()) {
    const token = $authService.getToken() || '';
    try {
      const jwtPayload = $authService.parseJwt(token);
      if (jwtPayload && jwtPayload.exp && jwtPayload.exp < Date.now() / 1000) {
        $authService.logout();
      }
    } catch {
      // ignore parse error
    }
  }

  isAuthenticated.value = $authService.isAuthenticated();
  await refresh();
  isAuthenticated.value = $authService.isAuthenticated(); // a conta pode ter sido bloqueada
};

watch(route, () => {
  checkIsAuthenticated();
});

onMounted(() => {
  checkIsAuthenticated();
});
</script>