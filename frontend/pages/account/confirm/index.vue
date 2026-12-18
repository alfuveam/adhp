<template>
  <div class="min-h-[calc(100vh-8rem)] flex items-center justify-center p-4 sm:p-6">
    <div class="w-full max-w-md study-card p-8 border-[#dce1d9] bg-[#ffffff] shadow-none space-y-6 text-center">
      <div
        class="inline-flex items-center justify-center w-12 h-12 rounded-lg border mb-1"
        :class="state === 'error' ? 'bg-rose-50 border-rose-200 text-rose-700' : 'bg-sky-900/5 border-slate-200 text-sky-800'"
      >
        <i
          class="pi text-lg"
          :class="{
            'pi-spin pi-spinner': state === 'loading',
            'pi-check': state === 'ok',
            'pi-times': state === 'error',
          }"
        ></i>
      </div>

      <div class="space-y-2" aria-live="polite">
        <h1 class="text-2xl font-semibold text-slate-800 tracking-tight">
          {{ state === 'loading' ? 'Confirmando seu e-mail…' : state === 'ok' ? 'E-mail confirmado' : 'Não foi possível confirmar' }}
        </h1>
        <p class="text-sm text-slate-600">{{ message }}</p>
      </div>

      <NuxtLink
        v-if="state !== 'loading'"
        :to="isAuthenticated ? dashboard : '/account/login'"
        class="study-btn-primary w-full py-3 rounded-lg text-sm font-semibold"
      >
        <span>{{ isAuthenticated ? 'Ir para meus estudos' : 'Entrar na conta' }}</span>
        <i class="pi pi-arrow-right text-sm"></i>
      </NuxtLink>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';

const route = useRoute();
const config = useRuntimeConfig();
const { $authService } = useNuxtApp();
const emailConfirmed = useState<boolean | null>('emailConfirmed', () => null);

const state = ref<'loading' | 'ok' | 'error'>('loading');
const message = ref('');
const isAuthenticated = ref(false);
const dashboard = ref('/dashboard_discente');

onMounted(async () => {
  isAuthenticated.value = $authService.isAuthenticated();
  if ($authService.isDocente()) dashboard.value = '/dashboard_docente';

  const token = String(route.query.token || '');
  if (!token) {
    state.value = 'error';
    message.value = 'O link de confirmação está incompleto. Abra o link direto do e-mail.';
    return;
  }
  try {
    const response = await fetch(config.public.BACKEND_API_URL + '/v1/confirm_email', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token }),
    });
    const data = await response.json().catch(() => ({}));
    if (response.ok) {
      state.value = 'ok';
      message.value = data.message || 'E-mail confirmado. Obrigado!';
      emailConfirmed.value = true;
    } else {
      state.value = 'error';
      message.value = data.error || 'Link de confirmação inválido.';
    }
  } catch {
    state.value = 'error';
    message.value = 'Não foi possível conectar ao servidor. Tente novamente.';
  }
});
</script>
