<template>
  <div
    v-if="authenticated && emailConfirmed === false"
    role="status"
    class="border-b border-amber-200 bg-amber-50 text-amber-900"
  >
    <div class="max-w-6xl mx-auto px-4 py-3 flex flex-col sm:flex-row sm:items-center gap-2 sm:gap-4 text-sm">
      <i class="pi pi-envelope hidden sm:block"></i>
      <p class="flex-1 leading-relaxed">
        <strong>Confirme seu e-mail.</strong> Enviamos um link para <strong>{{ email }}</strong>.
        Confira também a caixa de spam.
        <span v-if="isMicrosoft" class="block text-amber-800">
          Estamos com problemas para enviar e-mails para Hotmail, Outlook, Live e MSN; o link pode
          demorar ou não chegar. Você pode continuar usando o ADHP normalmente.
        </span>
      </p>
      <span v-if="feedback" class="text-amber-800" aria-live="polite">{{ feedback }}</span>
      <button
        type="button"
        :disabled="sending"
        class="self-start sm:self-auto px-3 py-1.5 rounded-md border border-amber-300 bg-white font-semibold hover:bg-amber-100 disabled:opacity-60"
        @click="resend"
      >
        {{ sending ? 'Enviando…' : 'Reenviar e-mail' }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
// Aviso exibido enquanto o e-mail do usuário logado não for confirmado.
import { computed, ref, watch } from 'vue';

const props = defineProps<{ authenticated: boolean }>();

const config = useRuntimeConfig();
const { $authService } = useNuxtApp();

// compartilhado com /account/confirm, que marca como confirmado sem novo fetch
const emailConfirmed = useState<boolean | null>('emailConfirmed', () => null);
const email = useState<string>('emailConfirmAddress', () => '');
const sending = ref(false);
const feedback = ref('');

const isMicrosoft = computed(() => /@(hotmail|outlook|live|msn|windowslive)\./i.test(email.value));

function authHeaders() {
  return {
    'Content-Type': 'application/json',
    Authorization: 'Bearer ' + $authService.getToken(),
  };
}

async function loadStatus() {
  try {
    const response = await fetch(config.public.BACKEND_API_URL + '/v1/email_status', {
      headers: authHeaders(),
    });
    if (!response.ok) return;
    const data = await response.json();
    email.value = data.email || '';
    emailConfirmed.value = !!data.email_confirmed;
  } catch {
    // sem conexão: não mostra o aviso
  }
}

async function resend() {
  if (sending.value) return;
  sending.value = true;
  feedback.value = '';
  try {
    const response = await fetch(config.public.BACKEND_API_URL + '/v1/resend_confirmation', {
      method: 'POST',
      headers: authHeaders(),
    });
    const data = await response.json().catch(() => ({}));
    feedback.value = data.message || data.error || '';
  } catch {
    feedback.value = 'Não foi possível conectar ao servidor.';
  } finally {
    sending.value = false;
  }
}

watch(
  () => props.authenticated,
  (auth) => {
    if (!auth) {
      emailConfirmed.value = null;
      email.value = '';
      feedback.value = '';
    } else if (emailConfirmed.value === null) {
      loadStatus();
    }
  },
  { immediate: true }
);
</script>
