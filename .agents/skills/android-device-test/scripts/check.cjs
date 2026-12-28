// Autoteste: página própria com um item que se arrasta. Confere a conexão, a calibração e
// os gestos sem depender de projeto nenhum. Uso: node check.cjs [captura.png]
const http = require('node:http');
const { connect, ok } = require('./phone.cjs');

const HTML = `<!doctype html><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Autoteste Android</title>
<style>body{margin:0;height:3000px;font:16px sans-serif;background:#111827;color:#fff}
#b,#i{position:absolute;left:40px;width:120px;height:60px;background:#1d4ed8}
#b{top:80px}#i{top:220px;touch-action:none;user-select:none;-webkit-touch-callout:none}</style>
<button id="b">toque</button><div id="i">arraste</div>
<script>let n=0;b.onclick=()=>b.dataset.n=++n;let o;
i.oncontextmenu=e=>e.preventDefault();
i.onpointerdown=e=>{o=[e.clientX-i.offsetLeft,e.clientY-i.offsetTop];i.setPointerCapture(e.pointerId)};
i.onpointermove=e=>{if(o){i.style.left=e.clientX-o[0]+'px';i.style.top=e.clientY-o[1]+'px'}};
i.onpointerup=i.onpointercancel=()=>{o=null}</script>`;

(async () => {
  const server = http.createServer((_, r) => r.setHeader('content-type', 'text/html; charset=utf-8').end(HTML));
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  const { port } = server.address();
  const origin = `http://autoteste.localhost:${port}`;
  let p;
  try {
    p = await connect({ url: `${origin}/`, ports: { [port]: port } });
    console.log(p.device);
    await p.go('/', '#i');

    const b = await p.box('#b');
    await p.tap(b.x, b.y);
    ok('toque', (await p.eval(() => document.querySelector('#b').dataset.n)) === '1');

    const from = await p.box('#i');
    const to = { x: from.x + 80, y: from.y + 150 };
    await p.record();
    await p.drag(from, to);
    const end = await p.box('#i');
    const miss = Math.round(Math.hypot(end.x - to.x, end.y - to.y));
    ok('segurar e arrastar', miss <= 6, `erro de ${miss}px`);
    const log = await p.events();
    ok('toque longo chegou e não cancelou', !log.some((e) => e.includes('cancel')), log.join(', '));

    if (process.argv[2]) await p.shot(process.argv[2]);

    await p.swipe(from.x + 100, 500, -300);
    const y = await p.eval(() => scrollY);
    ok('deslizar rola a página', y > 100, `${Math.round(y)}px`);
    ok('sem erros', !p.errors.filter((e) => !e.includes('favicon')).length, p.errors.join('; '));
  } finally {
    await p?.close({ clear: [origin] });
    server.closeAllConnections();
    server.close();
  }
})().catch((e) => {
  console.error(e.message);
  process.exitCode = 1;
});
