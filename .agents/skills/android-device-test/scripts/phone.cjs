// Controla uma aba do Chrome em um Android ligado por USB: gestos pelo adb, leitura pelo
// DevTools. Sem dependências; precisa do adb e do Node 22+ (WebSocket global).
const { spawn, execFileSync } = require('node:child_process');
const fs = require('node:fs');

const CHROME = 'com.android.chrome';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const adb = (...args) =>
  execFileSync('adb', args, { encoding: 'utf8', timeout: 20000, stdio: ['ignore', 'pipe', 'pipe'] }).trim();

const ok = (name, passed, detail = '') => {
  console.log(`${passed ? 'ok    ' : 'FALHOU'} ${name}${detail === '' ? '' : `  [${detail}]`}`);
  if (!passed) process.exitCode = 1;
};

function requireDevice() {
  if (typeof WebSocket === 'undefined') throw Error('Precisa do Node 22 ou mais novo.');
  let state;
  try {
    state = adb('get-state');
  } catch (e) {
    const msg = String(e.stderr || e.message);
    if (msg.includes('unauthorized'))
      throw Error('Aparelho não autorizado: desbloqueie a tela e aceite "Permitir depuração USB?".');
    if (msg.includes('more than one')) throw Error('Mais de um aparelho: defina ANDROID_SERIAL.');
    throw Error(`Nenhum aparelho pronto: ${msg.trim()}`);
  }
  if (state !== 'device') throw Error(`Aparelho em estado "${state}".`);
}

// Um "adb shell" aberto durante o teste; os comandos rodam um por vez.
function openShell() {
  const sh = spawn('adb', ['shell'], { stdio: ['pipe', 'pipe', 'ignore'] });
  let buffer = '';
  let pending = null;
  let count = 0;
  let queue = Promise.resolve();
  sh.stdin.on('error', () => {});
  sh.stdout.on('data', (d) => {
    buffer += d;
    if (pending && buffer.includes(pending.mark)) {
      const out = buffer.slice(0, buffer.indexOf(pending.mark));
      const { resolve } = pending;
      pending = null;
      buffer = '';
      resolve(out);
    }
  });
  sh.on('close', () => pending?.reject(Error('A conexão USB caiu.')));
  const run = (cmd) => {
    const next = queue.then(
      () =>
        new Promise((resolve, reject) => {
          if (sh.exitCode !== null) return reject(Error('A conexão USB caiu.'));
          const mark = `__FIM${++count}__`;
          pending = { mark, resolve, reject };
          sh.stdin.write(`${cmd}; echo ${mark}\n`);
        }),
    );
    queue = next.catch(() => {});
    return next;
  };
  return { run, end: () => sh.kill() };
}

async function connect({ url, ports }) {
  requireDevice();
  const start = new URL(url);
  const reversed = [];
  let forward;
  let shell;
  let ws;
  let closing = false;

  const release = () => {
    closing = true;
    shell?.end();
    ws?.close();
    for (const port of reversed) try { adb('reverse', '--remove', `tcp:${port}`); } catch {}
    if (forward) try { adb('forward', '--remove', `tcp:${forward}`); } catch {}
  };

  try {
    for (const [device, host] of Object.entries(ports)) {
      adb('reverse', `tcp:${device}`, `tcp:${host}`);
      reversed.push(device);
    }

    // Aba nova com uma marca só dela: as abas do usuário nunca são tocadas.
    const tag = `teste-${Date.now()}`;
    const opened = new URL(url);
    opened.hash = tag;
    adb('shell', `am start -a android.intent.action.VIEW -d '${opened.href.replace(/'/g, '%27')}' ${CHROME}`);
    forward = adb('forward', 'tcp:0', 'localabstract:chrome_devtools_remote');

    let target;
    for (let i = 0; i < 40 && !target; i++) {
      await sleep(500);
      const tabs = await fetch(`http://127.0.0.1:${forward}/json/list`).then((r) => r.json()).catch(() => []);
      target = tabs.find((t) => t.type === 'page' && t.url.endsWith(`#${tag}`));
    }
    if (!target)
      throw Error('A aba de teste não abriu: confira a tela (boas-vindas do Chrome? bloqueio?) e as portas.');

    ws = new WebSocket(target.webSocketDebuggerUrl);
    await new Promise((resolve, reject) => {
      ws.onopen = resolve;
      ws.onerror = () => reject(Error('DevTools recusou a conexão.'));
    });
  } catch (e) {
    release();
    throw e;
  }

  const calls = new Map();
  const contexts = new Map();
  const errors = [];
  let id = 0;
  const send = (method, params = {}, sessionId) =>
    new Promise((resolve, reject) => {
      if (ws.readyState !== WebSocket.OPEN) return reject(Error('A conexão USB caiu.'));
      calls.set(++id, { resolve, reject });
      ws.send(JSON.stringify({ id, method, params, ...(sessionId && { sessionId }) }));
    });
  ws.onclose = () => {
    if (closing) return;
    for (const c of calls.values()) c.reject(Error('A conexão USB caiu ou a aba foi fechada.'));
    calls.clear();
  };
  ws.onmessage = (event) => {
    const m = JSON.parse(event.data);
    if (m.id) {
      const call = calls.get(m.id);
      calls.delete(m.id);
      if (m.error) call?.reject(Error(m.error.message));
      else call?.resolve(m.result);
      return;
    }
    const p = m.params;
    if (m.method === 'Runtime.executionContextCreated' && p.context.auxData?.isDefault)
      contexts.set(p.context.origin, { contextId: p.context.id, sessionId: m.sessionId });
    else if (m.method === 'Target.attachedToTarget')
      send('Runtime.enable', {}, p.sessionId).catch(() => {});
    else if (m.method === 'Runtime.exceptionThrown')
      errors.push((p.exceptionDetails.exception?.description || p.exceptionDetails.text).slice(0, 200));
    else if (m.method === 'Network.responseReceived' && p.response.status >= 400)
      errors.push(`${p.response.status} ${p.response.url}`);
  };

  const evaluate = async (ctx, fn, arg) => {
    const r = await send(
      'Runtime.evaluate',
      {
        expression: `(${fn})(${arg === undefined ? '' : JSON.stringify(arg)})`,
        returnByValue: true,
        awaitPromise: true,
        ...(ctx && { contextId: ctx.contextId }),
      },
      ctx?.sessionId,
    );
    if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
    return r.result.value;
  };
  const page = (fn, arg) => evaluate(null, fn, arg);

  // Só age com o Chrome em foco e a aba de teste visível.
  const FOCUSED = `dumpsys window | grep mCurrentFocus | grep -q '${CHROME}/'`;
  const busy = () => Error('Aparelho em uso: a aba de teste não está na frente. Nenhum gesto foi enviado.');
  const assertVisible = async () => {
    if ((await page(() => document.visibilityState)) !== 'visible') throw busy();
  };
  const input = async (cmd) => {
    await assertVisible();
    const out = await shell.run(`if ${FOCUSED}; then input ${cmd} 2>&1; else echo SEM_FOCO; fi`);
    if (out.includes('SEM_FOCO')) throw busy();
    if (/error|exception/i.test(out)) throw Error(`input: ${out.trim().split('\n').pop()}`);
  };

  // A base da página não muda quando a barra de endereço some; o topo, sim.
  let scale;
  let left;
  let bottom;
  const toScreen = async (points) => {
    const vv = await page(() => ({ h: visualViewport.height, w: innerWidth, zoom: visualViewport.scale }));
    if (vv.zoom !== 1) throw Error('A página está com zoom: volte para 100%.');
    return points.map(({ x, y }) => {
      if (!(x >= 0 && x <= vv.w && y >= 0 && y <= vv.h))
        throw Error(`Ponto fora da tela: ${Math.round(x)},${Math.round(y)} (janela ${vv.w}x${vv.h}).`);
      return `${Math.round(x * scale + left)} ${Math.round(bottom - (vv.h - y) * scale)}`;
    });
  };

  const calibrate = async () => {
    // Um toque no meio da tela, escondido da página, mede onde ela começa.
    const s = await page(() => {
      window.__cal = null;
      const stop = (e) => {
        e.stopImmediatePropagation();
        if (e.cancelable) e.preventDefault();
        if (e.type === 'touchstart') window.__cal = { x: e.touches[0].clientX, y: e.touches[0].clientY };
      };
      const types = ['pointerdown', 'pointerup', 'touchstart', 'touchend', 'mousedown', 'mouseup', 'click'];
      for (const t of types) addEventListener(t, stop, { capture: true, passive: false });
      window.__calEnd = () => types.forEach((t) => removeEventListener(t, stop, { capture: true }));
      return { d: devicePixelRatio, w: screen.width, h: screen.height, vh: visualViewport.height };
    });
    const x = Math.round((s.w * s.d) / 2);
    const y = Math.round((s.h * s.d) / 2);
    try {
      await input(`tap ${x} ${y}`);
      await sleep(500);
    } finally {
      await page(() => window.__calEnd());
    }
    const got = await page(() => window.__cal);
    if (!got) throw Error('O toque não chegou à página: há algo por cima dela na tela?');
    scale = s.d;
    left = x - got.x * s.d;
    bottom = y - got.y * s.d + s.vh * s.d;
  };

  const api = {
    errors,
    send,
    eval: page,
    evalIn(origin, fn, arg) {
      const ctx = contexts.get(origin);
      if (!ctx) throw Error(`Sem iframe de ${origin}.`);
      return evaluate(ctx, fn, arg);
    },
    setCookie: (cookie) => send('Network.setCookie', cookie),

    async go(path, selector, settle = 1000) {
      await send('Page.navigate', { url: new URL(path, start).href });
      for (let i = 0; i < 50; i++) {
        await sleep(400);
        const found = await page((s) => document.readyState !== 'loading' && !!document.querySelector(s), selector)
          .catch(() => false);
        if (found) return sleep(settle);
      }
      throw Error(`"${selector}" não apareceu em ${path}.`);
    },

    box: (selector) =>
      page((s) => {
        const e = document.querySelector(s);
        if (!e) throw Error(`Elemento não encontrado: ${s}`);
        const r = e.getBoundingClientRect();
        return {
          x: r.x + r.width / 2, y: r.y + r.height / 2,
          left: r.left, top: r.top, right: r.right, bottom: r.bottom,
        };
      }, selector),

    async scrollTo(selector, fraction = 0.3) {
      const { top } = await api.box(selector);
      await page(
        ([t, f]) => scrollBy({ top: t - visualViewport.height * f, behavior: 'instant' }),
        [top, fraction],
      );
      await sleep(400);
    },

    async tap(x, y) {
      const [a] = await toScreen([{ x, y }]);
      await input(`tap ${a}`);
      await sleep(700);
    },
    async swipe(x, y, dy, ms = 250) {
      const [a, b] = await toScreen([{ x, y }, { x, y: y + dy }]);
      await input(`swipe ${a} ${b} ${ms}`);
      await sleep(1200);
    },
    async drag(from, to, ms = 2000) {
      const [a, b] = await toScreen([from, to]);
      await input(`draganddrop ${a} ${b} ${ms}`);
      await sleep(900);
    },

    record: () =>
      page(() => {
        const t0 = performance.now();
        window.__log = [];
        if (window.__recording) return;
        window.__recording = true;
        const types = [
          'pointerdown', 'pointermove', 'pointerup', 'pointercancel', 'touchstart', 'touchmove', 'touchend',
          'touchcancel', 'contextmenu', 'selectstart', 'dragstart', 'dragend', 'click', 'scroll',
        ];
        for (const type of types)
          addEventListener(
            type,
            (e) => {
              // pointermove e touchmove se alternam: junta com um dos dois últimos.
              const same = window.__log.slice(-2).find((l) => l.type === type);
              if (same) return void same.n++;
              const el = e.target instanceof Element ? e.target : e.target.parentElement;
              window.__log.push({ ms: Math.round(performance.now() - t0), type, n: 1, on: el?.tagName.toLowerCase() });
            },
            { capture: true, passive: true },
          );
      }),
    events: () => page(() => window.__log.map((e) => `${e.ms}ms ${e.type}${e.n > 1 ? ` x${e.n}` : ''} ${e.on || ''}`)),

    async shot(file) {
      await assertVisible();
      if (!(await shell.run(`if ${FOCUSED}; then echo SIM; fi`)).includes('SIM')) throw busy();
      fs.writeFileSync(file, execFileSync('adb', ['exec-out', 'screencap', '-p'], { maxBuffer: 5e7, timeout: 20000 }));
    },

    async close({ clear = [] } = {}) {
      const undone = [];
      for (const origin of clear)
        await send('Storage.clearDataForOrigin', { origin, storageTypes: 'all' }).catch(() => undone.push(origin));
      // Cookies com Domain podem sobrar do comando acima: apaga os que essas origens enxergam.
      if (clear.length)
        try {
          const { cookies } = await send('Network.getCookies', { urls: clear });
          for (const { name, domain, path } of cookies) await send('Network.deleteCookies', { name, domain, path });
        } catch {
          undone.push('cookies');
        }
      closing = true;
      const closed = await fetch(`http://127.0.0.1:${forward}/json/close/${targetId}`, {
        signal: AbortSignal.timeout(5000),
      }).then((r) => r.ok, () => false);
      release();
      if (undone.length) console.warn(`Não foi possível limpar: ${undone.join(', ')}`);
      if (!closed) console.warn(`Feche no aparelho a aba ${start.host}.`);
    },
  };
  const targetId = ws.url.split('/').pop();

  try {
    shell = openShell();
    await send('Runtime.enable');
    await send('Page.enable');
    await send('Network.enable');
    await send('Target.setAutoAttach', { autoAttach: true, waitForDebuggerOnStart: false, flatten: true });
    const ua = await page(() => navigator.userAgent);
    api.device = `${adb('shell', 'getprop ro.product.model')}, Android ${adb('shell', 'getprop ro.build.version.release')}, Chrome ${ua.match(/Chrome\/(\d+)/)?.[1]}`;
    await calibrate();
  } catch (e) {
    await api.close();
    throw e;
  }
  return api;
}

module.exports = { connect, ok, sleep };
