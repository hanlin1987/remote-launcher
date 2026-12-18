/* 远程启动 · 统一控制台（iStoreOS 网关前端） */
const app = document.getElementById('app');
const modalRoot = document.getElementById('modal-root');
const toastEl = document.getElementById('toast');

const S = {
  authRequired: false,
  authed: false,
  hosts: [],
  status: {},          // id -> { online, states, error, deviceId }
  view: 'list',        // 'list' | 'detail'
  cur: null,
  filter: 'all',       // 'all' | 'running' | 'stopped'
  modal: null,         // { mode, host }
  dragId: null,
  pollInFlight: false,
  cmdBusy: null,       // 正在发送的 hostId:entryId，防止重复启停
  loaded: false,
  lastSync: 0,
  renderedSig: '',     // 当前 DOM 对应的结构指纹
};

/* ---------------------------------------------------------------- 图标 */
const svg = (body, cls = '') =>
  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9"
     stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="${cls}">${body}</svg>`;

const I = {
  monitor: svg('<rect x="2.6" y="4.1" width="18.8" height="12.9" rx="2.7"/><path d="M8.6 20.7h6.8M12 17v3.7"/>'),
  plus: svg('<path d="M12 5.4v13.2M5.4 12h13.2"/>'),
  refresh: svg('<path d="M20.3 11.4a8.3 8.3 0 1 0-2.5 5.9"/><path d="M20.5 4.6v6.8h-6.8"/>'),
  up: svg('<path d="M6.4 14.6 12 9l5.6 5.6"/>'),
  down: svg('<path d="M6.4 9.4 12 15l5.6-5.6"/>'),
  sliders: svg('<path d="M3.8 7.6h8.4M17.4 7.6h2.8M3.8 16.4h2.8M11.6 16.4h8.6"/><circle cx="15" cy="7.6" r="2.5"/><circle cx="9" cy="16.4" r="2.5"/>'),
  power: svg('<path d="M12 3.4v8.2"/><path d="M6.7 6.6a8 8 0 1 0 10.6 0"/>'),
  chevron: svg('<path d="M9.6 5.6 16 12l-6.4 6.4"/>', 'chev-svg'),
  back: svg('<path d="M14.4 5.6 8 12l6.4 6.4"/>'),
  offline: svg('<path d="M3.4 3.4 20.6 20.6"/><path d="M8.4 4.5A8.3 8.3 0 0 1 20.3 12c0 1.8-.6 3.5-1.6 4.8"/><path d="M6.1 7.2A8.3 8.3 0 0 0 12 20.3c1.3 0 2.5-.3 3.6-.9"/>'),
  box: svg('<path d="M4 8.2 12 4l8 4.2v7.6L12 20l-8-4.2z"/><path d="M4 8.2l8 4.2 8-4.2M12 12.4V20"/>'),
  loader: svg('<path d="M12 3.4a8.6 8.6 0 1 0 8.6 8.6"/>', 'spin'),
};

const esc = (s) => String(s ?? '').replace(/[&<>"']/g, c => ({
  '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
}[c]));

async function api(path, opts = {}) {
  // 状态接口绝不走浏览器缓存，否则会一直显示旧的「离线」
  const res = await fetch(path, { credentials: 'same-origin', cache: 'no-store', ...opts });
  let data = {};
  try { data = await res.json(); } catch (_) { /* ignore */ }
  if (res.status === 401) {
    S.authed = false;
    render();
    throw new Error('unauthorized');
  }
  return { ok: res.ok, status: res.status, data };
}

function toast(msg) {
  toastEl.textContent = msg;
  toastEl.classList.add('show');
  clearTimeout(toast._t);
  toast._t = setTimeout(() => toastEl.classList.remove('show'), 2400);
}

function isRunning(state) {
  return state === 'running' || state === 'starting';
}

function stateText(state) {
  switch (state) {
    case 'running': return '运行中';
    case 'starting': return '启动中';
    case 'stopping': return '关闭中';
    case 'stopped': return '已停止';
    case 'offline': return '离线';
    case 'error': return '出错';
    default: return '未知';
  }
}

function iconSrc(icon) {
  return (icon && icon.startsWith('data:image/')) ? icon : 'icon.png';
}

function entries(id) {
  const st = S.status[id];
  return (st && st.states) ? st.states : [];
}

function clockText(ts) {
  return new Date(ts).toLocaleTimeString('zh-CN', { hour12: false, hour: '2-digit', minute: '2-digit' });
}

/* ---------------------------------------------------------------- 数据 */
async function bootstrap() {
  try {
    const { data } = await api('/api/bootstrap');
    S.authRequired = !!data.authRequired;
    S.authed = !!data.authed;
    S.hosts = Array.isArray(data.hosts) ? data.hosts : [];
  } catch (e) {
    S.error = '无法连接网关，请确认网关服务已启动';
  }
  render();
  if (S.authed) startPolling();
}

let pollTimer = null;
let visibilityBound = false;
function startPolling() {
  if (pollTimer) clearInterval(pollTimer);
  poll();                                  // 打开页面立刻检测一次
  pollTimer = setInterval(poll, 3000);     // 之后每 3 秒自动刷新
  if (!visibilityBound) {                  // 从后台切回前台立刻刷新
    visibilityBound = true;
    document.addEventListener('visibilitychange', () => {
      if (!document.hidden) poll();
    });
  }
}

async function pollOne(id) {
  // 防御：必须传字符串 id。
  if (typeof id !== 'string' || !id) return;
  try {
    const { data } = await api('/api/status?id=' + encodeURIComponent(id));
    S.status[id] = (data && typeof data === 'object')
      ? data
      : { online: false, states: [], error: '返回数据异常' };
  } catch (_) {
    S.status[id] = { online: false, states: [], error: '无法连接' };
  }
}

async function poll() {
  if (!S.authed || S.pollInFlight) return;
  S.pollInFlight = true;
  try {
    await Promise.all(S.hosts.map(h => pollOne(h.id)));
    S.loaded = true;
    S.lastSync = Date.now();
    // 弹窗（添加/编辑）打开时绝不重绘页面，否则正在输入的内容会被清空。
    if (S.modal) return;
    applyStatus();
  } finally {
    S.pollInFlight = false;
  }
}

/* ---------------------------------------------------------------- 渲染 */
function sig() {
  const hs = S.hosts.map(h => [h.id, h.name, h.addr, h.remark || ''].join('\u0001')).join('\u0002');
  if (S.view === 'detail') {
    const es = entries(S.cur).map(e => [e.entryId, e.name || '', e.icon || '', e.kind || ''].join('\u0001')).join('\u0002');
    return 'd\u0003' + S.cur + '\u0003' + S.filter + '\u0003' + hs + '\u0003' + es;
  }
  return 'l\u0003' + hs;
}

function render() {
  if (S.authRequired && !S.authed) { renderLogin(); return; }
  app.innerHTML = S.view === 'detail' ? renderDetail() : renderList();
  S.renderedSig = sig();
  bindAppEvents();
  syncShutdownButtons();
}

/* 状态变化时：结构没变就原地打补丁，绝不重建 DOM */
function applyStatus() {
  if (S.view === 'detail' && !S.hosts.find(h => h.id === S.cur)) S.view = 'list';
  if (sig() !== S.renderedSig) {
    const y = window.scrollY;
    render();
    window.scrollTo(0, y);
    return;
  }
  patchLive();
}

function pillFor(id) {
  const st = S.status[id];
  const checking = !S.loaded && !st;
  const online = !!st?.online;
  return {
    online,
    checking,
    cls: checking ? 'checking' : (online ? 'on' : ''),
    text: checking ? '检测中' : (online ? '在线' : '离线'),
  };
}

/* 明确离线的电脑禁用关机按钮，别让人点了才说连不上 */
function syncShutdownButtons() {
  document.querySelectorAll('[data-act="shutdown"]').forEach(btn => {
    const st = S.status[btn.dataset.id];
    const off = !!st && !st.online;
    btn.disabled = off;
    btn.title = off ? '电脑离线，无法关机' : '关机（需二次确认）';
  });
}

function patchLive() {
  syncShutdownButtons();
  if (S.view === 'detail') {
    const p = pillFor(S.cur);
    const pill = document.getElementById('detail-pill');
    if (pill) {
      pill.className = 'pill ' + p.cls;
      const label = pill.querySelector('.pill-label');
      if (label) label.textContent = p.text;
    }
    const all = entries(S.cur);
    const running = all.filter(e => isRunning(e.state)).length;
    setText('n-total', all.length);
    setText('n-run', running);
    setText('n-stop', Math.max(0, all.length - running));
    // 亮度：用户正在拖动时不覆盖，避免打断操作。
    const range = document.getElementById('bright-range');
    const stCur = S.status[S.cur];
    if (range && document.activeElement !== range && stCur?.brightness?.supported) {
      range.value = stCur.brightness.value;
      setText('bright-val', stCur.brightness.value + '%');
    }
    document.querySelectorAll('.tile[data-entry]').forEach(t => {
      const e = all.find(x => x.entryId === t.dataset.entry);
      if (!e) return;
      const run = isRunning(e.state);
      t.classList.toggle('running', run);
      t.querySelector('.tile-img')?.classList.toggle('off', !run);
      t.querySelector('.tile-flag')?.classList.toggle('run', run);
      const st = t.querySelector('.tile-state');
      if (st) {
        st.textContent = stateText(e.state);
        st.classList.toggle('run', run);
      }
    });
    return;
  }

  setText('host-count', S.hosts.length);
  setText('online-count', S.hosts.filter(h => S.status[h.id]?.online).length);
  const sync = document.getElementById('sync-time');
  if (sync) sync.textContent = S.loaded ? ' · ' + clockText(S.lastSync) : ' · 正在检测…';

  document.querySelectorAll('.host-card[data-id]').forEach(card => {
    const id = card.dataset.id;
    const p = pillFor(id);
    card.classList.toggle('online', !p.checking && p.online);
    card.classList.toggle('offline', !p.checking && !p.online);
    const pill = card.querySelector('.pill');
    if (pill) {
      pill.className = 'pill ' + p.cls;
      const label = pill.querySelector('.pill-label');
      if (label) label.textContent = p.text;
    }
  });
}

function setText(id, v) {
  const el = document.getElementById(id);
  if (el) el.textContent = v;
}

function renderLogin() {
  app.innerHTML = `
  <div class="login-wrap">
    <div class="dialog">
      <h3>远程启动 · 统一控制台</h3>
      <p class="hint">这台网关已开启访问口令，请输入后继续。</p>
      <div class="field">
        <label>访问口令</label>
        <input id="login-pwd" type="password" autocomplete="current-password" placeholder="请输入口令">
      </div>
      <div class="err" id="login-err"></div>
      <div class="dialog-actions">
        <button class="btn primary" data-act="login">进入</button>
      </div>
    </div>
  </div>`;
  S.renderedSig = 'login';
  const input = document.getElementById('login-pwd');
  input.addEventListener('keydown', e => { if (e.key === 'Enter') doLogin(); });
  app.querySelector('[data-act="login"]').addEventListener('click', doLogin);
  setTimeout(() => input.focus(), 50);
}

async function doLogin() {
  const pwd = document.getElementById('login-pwd').value;
  const errEl = document.getElementById('login-err');
  try {
    const { ok, data } = await api('/api/login', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ password: pwd })
    });
    if (!ok) { errEl.textContent = data.error || '口令不正确'; return; }
    S.authed = true;
    await bootstrap();
  } catch (e) {
    errEl.textContent = '登录失败，请重试';
  }
}

function renderList() {
  const hosts = S.hosts;
  const onlineCount = hosts.filter(h => S.status[h.id]?.online).length;

  const cards = hosts.map((h) => {
    const p = pillFor(h.id);
    const cls = p.checking ? '' : (p.online ? 'online' : 'offline');
    return `
    <div class="host-card ${cls}" data-id="${esc(h.id)}" draggable="true">
      <div class="host-badge">${I.monitor}</div>
      <div class="host-main">
        <div class="host-name">${esc(h.name)}</div>
        <div class="host-addr">${esc(h.addr)}</div>
        ${h.remark ? `<div class="host-remark">${esc(h.remark)}</div>` : ''}
      </div>
      <div class="host-right">
        <span class="pill ${p.cls}"><i class="dot"></i><span class="pill-label">${p.text}</span></span>
        <div class="host-actions">
          <button class="btn mini power-mini" data-act="shutdown" data-id="${esc(h.id)}" title="关机（需二次确认）" aria-label="关机">${I.power}</button>
          <button class="btn mini" data-act="up" data-id="${esc(h.id)}" title="上移" aria-label="上移">${I.up}</button>
          <button class="btn mini" data-act="down" data-id="${esc(h.id)}" title="下移" aria-label="下移">${I.down}</button>
          <button class="btn mini" data-act="edit" data-id="${esc(h.id)}" title="管理这台电脑" aria-label="管理">${I.sliders}</button>
        </div>
      </div>
      <span class="chev">${I.chevron}</span>
    </div>`;
  }).join('');

  const body = hosts.length ? cards : `
    <div class="empty">
      <div class="empty-icon">${I.monitor}</div>
      <h3>还没有添加电脑</h3>
      <p>点右上角的「+」，把运行了「远程启动服务端.exe」的电脑加进来。</p>
      <button class="btn primary" data-act="add">添加第一台电脑</button>
    </div>`;

  return `
  <div class="wrap">
    <div class="head">
      <img class="logo" src="icon.png" alt="">
      <div class="head-text">
        <h1>远程启动</h1>
        <p>iStoreOS 托管 · 所有电脑集中管理</p>
      </div>
    </div>

    <div class="toolbar">
      <div class="tl">
        <span class="section-title">我的电脑</span>
        <span class="section-sub"><b id="host-count">${hosts.length}</b> 台 · <b id="online-count">${onlineCount}</b> 台在线<i id="sync-time">${S.loaded ? ' · ' + clockText(S.lastSync) : ' · 正在检测…'}</i></span>
      </div>
      <button class="btn icon-btn" data-act="refresh" title="刷新状态" aria-label="刷新状态">${I.refresh}</button>
      <button class="btn primary icon-btn" data-act="add" title="添加电脑" aria-label="添加电脑">${I.plus}</button>
    </div>

    ${S.error ? `<div class="notice">${esc(S.error)}</div>` : ''}
    ${body}

    <details class="help-fold">
      <summary>${I.chevron}<span>使用说明</span></summary>
      <div class="notice">
        <b>怎么连：</b>电脑上运行「远程启动服务端.exe」，手机与它同一局域网。<br>
        添加时填 <b>电脑IP:17890</b>（例如 192.168.1.100:17890），若改过端口就填实际端口。<br>
        <b>状态：</b>打开页面、切回前台、点刷新都会立即检测，之后每 3 秒自动刷新。<br>
        <b>关机：</b>点卡片上的电源图标，二次确认后约 10 秒关机；需电脑上运行 V17+ 服务端。<br>
        <b>排序：</b>按住卡片拖动，或用 ↑ ↓ 按钮。清单存在路由器上，换手机打开同一地址即可看到。
      </div>
    </details>
  </div>`;
}

/* 屏幕亮度卡片：支持调节时给滑块，不支持时给出说明。
   注意：亮度值不放进 sig()，否则每次拖动都会触发整页重绘。 */
function brightnessCard(hostId, st) {
  const b = st?.brightness;
  if (!st?.online) return '';
  if (!b || !b.supported) {
    const note = b?.note || '这台电脑不支持软件调节亮度';
    return `<div class="bright-card" data-bright-card>
      <div class="bright-head">${I.monitor}<span>屏幕亮度</span></div>
      <div class="bright-note">${esc(note)}</div>
    </div>`;
  }
  const modeNote = b.mode === 'wmi' ? '笔记本背光' : '软件调光（画面变暗）';
  return `<div class="bright-card" data-bright-card data-host="${esc(hostId)}">
    <div class="bright-head">${I.monitor}<span>屏幕亮度</span><b class="bright-val" id="bright-val">${b.value}%</b></div>
    <div class="bright-slider">
      <span>0</span>
      <input type="range" min="0" max="100" step="1" value="${b.value}"
             id="bright-range" data-host="${esc(hostId)}" aria-label="屏幕亮度">
      <span>100</span>
    </div>
    <div class="bright-foot">${esc(modeNote)} · 松手后生效</div>
  </div>`;
}

function renderDetail() {
  const h = S.hosts.find(x => x.id === S.cur);
  if (!h) { S.view = 'list'; S.cur = null; return renderList(); }
  const raw = S.status[h.id];
  const checking = !raw;
  const st = raw || { online: false, states: [] };
  const all = entries(h.id);
  const running = all.filter(e => isRunning(e.state)).length;
  let shown = all;
  if (S.filter === 'running') shown = all.filter(e => isRunning(e.state));
  if (S.filter === 'stopped') shown = all.filter(e => !isRunning(e.state));

  const tiles = shown.map(e => {
    const run = isRunning(e.state);
    return `
    <div class="tile ${run ? 'running' : ''}" data-act="toggle" data-id="${esc(h.id)}" data-entry="${esc(e.entryId)}">
      <span class="tile-flag ${run ? 'run' : ''}"></span>
      <img class="tile-img ${run ? '' : 'off'}" src="${esc(iconSrc(e.icon))}" alt="">
      <div class="tile-name" title="${esc(e.name || e.entryId)}">${esc(e.name || e.entryId)}</div>
      <div class="tile-state ${run ? 'run' : ''}">${stateText(e.state)}</div>
    </div>`;
  }).join('');

  const grid = checking
    ? `<div class="empty"><div class="empty-icon">${I.loader}</div><h3>正在检测</h3><p>正在连接这台电脑，请稍候。</p></div>`
    : (!st.online
      ? `<div class="empty"><div class="empty-icon">${I.offline}</div><h3>电脑离线</h3><p>${esc(st.error || '无法连接该电脑，检查它是否开机、地址是否正确。')}</p></div>`
      : (shown.length ? `<div class="grid">${tiles}</div>`
        : `<div class="empty"><div class="empty-icon">${I.box}</div><h3>这里没有条目</h3><p>${all.length ? '切换上面的筛选看看' : '在这台电脑的设置面板里添加要启动的程序'}</p></div>`));

  const p = pillFor(h.id);

  return `
  <div class="wrap">
    <div class="back" data-act="back">${I.back}<span>返回电脑列表</span></div>
    <div class="detail-head">
      <div class="host-badge">${I.monitor}</div>
      <div class="dh-main">
        <h2>${esc(h.name)}</h2>
        <div class="sub">${esc(h.addr)}${h.remark ? ' · ' + esc(h.remark) : ''}</div>
      </div>
      <span class="pill ${p.cls}" id="detail-pill"><i class="dot"></i><span class="pill-label">${p.text}</span></span>
    </div>

    <div class="stat-row">
      <div class="stat"><div class="num blue" id="n-total">${all.length}</div><div class="lbl">条目总数</div></div>
      <div class="stat"><div class="num green" id="n-run">${running}</div><div class="lbl">运行中</div></div>
      <div class="stat"><div class="num" id="n-stop">${Math.max(0, all.length - running)}</div><div class="lbl">已停止</div></div>
    </div>

    ${brightnessCard(h.id, st)}

    <div class="seg">
      <button data-act="filter" data-v="all" class="${S.filter === 'all' ? 'active' : ''}">全部</button>
      <button data-act="filter" data-v="running" class="${S.filter === 'running' ? 'active' : ''}">运行中</button>
      <button data-act="filter" data-v="stopped" class="${S.filter === 'stopped' ? 'active' : ''}">已停止</button>
    </div>

    ${grid}
    <div class="shutdown-row">
      <button class="btn danger shutdown-btn" id="detail-shutdown" data-act="shutdown" data-id="${esc(h.id)}">${I.power}<span>关闭这台电脑</span></button>
      <span class="shutdown-tip">需二次确认 · 约 10 秒后关机 · 电脑上可执行 shutdown /a 取消</span>
    </div>
    <div class="notice">点击图标启动；再点一次关闭。彩色 = 运行中，灰色 = 已停止。状态每 3 秒自动刷新。</div>
  </div>`;
}

/* ---------------------------------------------------------------- 事件 */
function bindAppEvents() {
  // 用 on* 属性而非 addEventListener：render() 会重复执行，
  // 用 addEventListener 会让监听器无限累积。
  app.onclick = async (e) => {
    const el = e.target.closest('[data-act]');
    if (!el) {
      const card = e.target.closest('.host-card');
      if (card && S.view === 'list') openDetail(card.dataset.id);
      return;
    }
    const act = el.dataset.act;
    const id = el.dataset.id;
    switch (act) {
      case 'login': doLogin(); break;
      case 'add': openHostModal('add', null); break;
      case 'edit': openHostModal('edit', S.hosts.find(h => h.id === id)); break;
      case 'shutdown': openShutdownModal(id); break;
      case 'up': case 'down': moveHost(id, act === 'up' ? -1 : 1); break;
      case 'refresh': toast('正在刷新状态…'); poll(); break;
      case 'back': S.view = 'list'; S.cur = null; S.filter = 'all'; render(); window.scrollTo(0, 0); break;
      case 'filter': S.filter = el.dataset.v; render(); break;
      case 'toggle': toggleEntry(id, el.dataset.entry); break;
    }
  };

  // 亮度滑块：拖动时只更新数字显示，松手（change）才发命令，避免刷屏。
  app.oninput = (e) => {
    if (e.target && e.target.id === 'bright-range') {
      const v = e.target.value;
      const label = document.getElementById('bright-val');
      if (label) label.textContent = v + '%';
    }
  };
  app.onchange = (e) => {
    if (e.target && e.target.id === 'bright-range') {
      setBrightness(e.target.dataset.host, parseInt(e.target.value, 10));
    }
  };

  app.ondragstart = (e) => {
    const card = e.target.closest('.host-card');
    if (!card) return;
    S.dragId = card.dataset.id;
    card.classList.add('dragging');
    e.dataTransfer.effectAllowed = 'move';
  };
  app.ondragend = () => {
    document.querySelectorAll('.host-card').forEach(c => c.classList.remove('dragging', 'drag-over'));
    S.dragId = null;
  };
  app.ondragover = (e) => {
    const card = e.target.closest('.host-card');
    if (!card || !S.dragId) return;
    e.preventDefault();
    document.querySelectorAll('.host-card').forEach(c => c.classList.remove('drag-over'));
    if (card.dataset.id !== S.dragId) card.classList.add('drag-over');
  };
  app.ondrop = (e) => {
    const card = e.target.closest('.host-card');
    if (!card || !S.dragId) return;
    e.preventDefault();
    const from = S.dragId, to = card.dataset.id;
    document.querySelectorAll('.host-card').forEach(c => c.classList.remove('dragging', 'drag-over'));
    S.dragId = null;
    if (from !== to) reorderByDrag(from, to);
  };
}

function openDetail(id) {
  S.cur = id; S.view = 'detail'; S.filter = 'all';
  render(); window.scrollTo(0, 0);
  pollOne(id).then(applyStatus);
}

/* ---------------------------------------------------------------- 关机 */
function openShutdownModal(hostId) {
  const h = S.hosts.find(x => x.id === hostId);
  if (!h) return;
  S.modal = { mode: 'shutdown', host: h };
  renderModal();
}

async function shutdownHost(hostId) {
  const key = hostId + ':shutdown';
  if (S.cmdBusy === key) return;                 // 防连点：只发一次关机命令
  const st = S.status[hostId];
  if (st && !st.online) { toast('电脑已离线，无需关机'); return; }

  S.cmdBusy = key;
  toast('正在发送关机命令…');
  let delivered = false;
  try {
    const { ok, data } = await api('/api/cmd?id=' + encodeURIComponent(hostId), {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ type: 'shutdown', confirm: true })
    });
    if (!ok) { toast(data.error || '关机命令发送失败'); return; }

    if (data && data.entryId === '__shutdown__') {
      // V17+ 服务端会回一个带保留 id 的状态事件；error 表示 shutdown.exe 失败
      if (data.state === 'error') { toast(data.msg || '关机失败'); return; }
      toast('关机命令已发送，约 10 秒后关机');
      delivered = true;
    } else {
      // 旧版 exe 不认识 shutdown，会走 default 分支回 {"ok":true}。
      // 不能当成成功，明确提示升级，避免「点了没反应」。
      toast('这台电脑的服务端不支持远程关机，请升级到 V17+ 的 exe');
      return;
    }
  } catch (e) {
    toast('关机命令发送失败');
    return;
  } finally {
    if (S.cmdBusy === key) S.cmdBusy = null;
  }

  if (!delivered) return;
  await pollOne(hostId);
  applyStatus();
  // 10 秒宽限 + 关机过程，稍后再复查一次让卡片正确变成离线
  setTimeout(async () => { await pollOne(hostId); applyStatus(); }, 12000);
}

async function toggleEntry(hostId, entryId) {
  const key = hostId + ':' + entryId;
  // PC 端启停是同步执行的，响应可能要几秒。先上锁，避免用户看着没反应
  // 连点两次造成「启动两次 / 关两次」。
  if (S.cmdBusy === key) return;
  const e = entries(hostId).find(x => x.entryId === entryId);
  if (!e) return;
  const run = isRunning(e.state);
  S.cmdBusy = key;
  toast(run ? '正在关闭…' : '正在启动…');

  let timedOut = false, failed = false;
  try {
    const { ok, data } = await api('/api/cmd?id=' + encodeURIComponent(hostId), {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ type: run ? 'stop' : 'start', entryId })
    });
    if (!ok) {
      failed = true;
      toast(data.error || '命令发送失败');
    } else if (data && data.timeout) {
      // 网关等 PC 响应超时，但 PC 仍在线、命令已送达。
      // 绝不再报「无法连接」，只提示刷新状态。
      timedOut = true;
      toast('命令已送达，正在刷新状态…');
    } else {
      toast('已发送，正在刷新状态…');
    }
  } catch (err) {
    failed = true;
    toast('命令发送失败');
  }

  // 无论成功还是「已送达」，都刷新一次状态。
  // PC 同步执行启停可能比网关还慢，超时/失败时延迟再复查一次，
  // 保证最终显示的是真实状态，而不是那条误导性的提示。
  try {
    await pollOne(hostId);
    applyStatus();
    if (timedOut || failed) {
      setTimeout(async () => {
        await pollOne(hostId);
        applyStatus();
      }, 2500);
    }
  } finally {
    if (S.cmdBusy === key) S.cmdBusy = null;
  }
}

async function setBrightness(hostId, value) {
  if (!hostId || Number.isNaN(value)) return;
  if (!S.hosts.find(h => h.id === hostId)) return;
  toast('正在调节亮度…');
  try {
    const { ok, data } = await api('/api/cmd?id=' + encodeURIComponent(hostId), {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ type: 'brightness', value: Math.max(0, Math.min(100, value)) })
    });
    if (!ok) {
      toast(data.error || '亮度调节失败');
    } else {
      toast('亮度已调节');
    }
  } catch (err) {
    toast('亮度调节失败');
  }
  // 回读一次真实亮度（用户可能又拖了，或电脑端不支持）。
  await pollOne(hostId);
  applyStatus();
}

async function saveHosts(req) {
  try {
    const { ok, data } = await api('/api/hosts', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(req)
    });
    if (!ok) { toast(data.error || '保存失败'); return false; }
    S.hosts = data.hosts || [];
    return true;
  } catch (e) { toast('保存失败'); return false; }
}

async function moveHost(id, delta) {
  const ids = S.hosts.map(h => h.id);
  const i = ids.indexOf(id);
  const j = i + delta;
  if (i < 0 || j < 0 || j >= ids.length) return;
  [ids[i], ids[j]] = [ids[j], ids[i]];
  if (await saveHosts({ action: 'reorder', ids })) render();
}

async function reorderByDrag(from, to) {
  const ids = S.hosts.map(h => h.id).filter(x => x !== from);
  const idx = ids.indexOf(to);
  ids.splice(idx, 0, from);
  if (await saveHosts({ action: 'reorder', ids })) render();
}

/* ---------------------------------------------------------------- 弹窗 */
function renderModal() {
  if (!S.modal) { modalRoot.innerHTML = ''; return; }
  const m = S.modal;
  const h = m.host || {};
  const isEdit = m.mode === 'edit';

  if (m.mode === 'shutdown') {
    modalRoot.innerHTML = `
    <div class="overlay" id="overlay">
      <div class="dialog confirm-dialog">
        <div class="confirm-icon">${I.power}</div>
        <h3>确认关闭「${esc(h.name || '这台电脑')}」？</h3>
        <p class="hint">
          即将关闭 <b>${esc(h.addr || '')}</b> 这台电脑。<br>
          约 10 秒后系统开始关机，<b>请先保存好正在编辑的文件</b>。<br>
          反悔了可在电脑上执行 <b>shutdown /a</b> 取消（10 秒内）。<br>
          关机后需要手动开机，或由主板 / 路由器开启网络唤醒。
        </p>
        <div class="dialog-actions">
          <span style="flex:1"></span>
          <button class="btn ghost" data-m="cancel">取消</button>
          <button class="btn danger" data-m="shutdown-confirm">确认关机</button>
        </div>
      </div>
    </div>`;
    modalRoot.querySelector('#overlay').addEventListener('click', e => {
      if (e.target.id === 'overlay') closeModal();
    });
    modalRoot.querySelectorAll('[data-m]').forEach(b => b.addEventListener('click', () => onModalAction(b.dataset.m)));
    return;
  }

  modalRoot.innerHTML = `
  <div class="overlay" id="overlay">
    <div class="dialog">
      <h3>${isEdit ? '管理这台电脑' : '添加电脑'}</h3>
      <p class="hint">电脑需运行「远程启动服务端.exe」，并与手机在同一局域网。</p>
      <div class="field">
        <label>名称</label>
        <input id="f-name" value="${esc(h.name || '')}" placeholder="例如 客厅电脑" autocomplete="off" spellcheck="false">
      </div>
      <div class="field">
        <label>地址（IP:端口）</label>
        <input id="f-addr" value="${esc(h.addr || '')}" placeholder="192.168.1.100:17890"
               inputmode="text" autocomplete="off" spellcheck="false" autocapitalize="off">
      </div>
      <div class="field">
        <label>备注（可留空）</label>
        <input id="f-remark" value="${esc(h.remark || '')}" placeholder="例如 二楼 / 主力机" autocomplete="off" spellcheck="false">
      </div>
      <div class="err" id="f-err"></div>
      <div class="dialog-actions">
        ${isEdit ? '<button class="btn danger" data-m="delete">删除</button>' : ''}
        <span style="flex:1"></span>
        <button class="btn ghost" data-m="cancel">取消</button>
        <button class="btn primary" data-m="save">保存</button>
      </div>
    </div>
  </div>`;
  modalRoot.querySelector('#overlay').addEventListener('click', e => {
    if (e.target.id === 'overlay') closeModal();
  });
  modalRoot.querySelectorAll('[data-m]').forEach(b => b.addEventListener('click', () => onModalAction(b.dataset.m)));
  const addr = modalRoot.querySelector('#f-addr');
  addr.addEventListener('blur', () => {
    // 只填了 IP 时自动补默认端口，少打字、少出错
    const v = addr.value.trim();
    if (/^\d{1,3}(\.\d{1,3}){3}$/.test(v)) addr.value = v + ':17890';
  });
  modalRoot.querySelectorAll('input').forEach(i => i.addEventListener('keydown', e => {
    if (e.key === 'Enter') onModalAction('save');
    if (e.key === 'Escape') closeModal();
  }));
  setTimeout(() => {
    const el = modalRoot.querySelector(isEdit ? '#f-name' : '#f-name');
    el?.focus();
    el?.setSelectionRange(el.value.length, el.value.length);
  }, 60);
}

function openHostModal(mode, host) { S.modal = { mode, host }; renderModal(); }
function closeModal() { S.modal = null; renderModal(); applyStatus(); }

async function onModalAction(action) {
  if (action === 'cancel') { closeModal(); return; }
  if (action === 'shutdown-confirm') {
    const id = S.modal.host?.id;
    closeModal();
    if (id) shutdownHost(id);
    return;
  }
  const h = S.modal.host || {};
  if (action === 'delete') {
    if (!confirm('确定删除「' + (h.name || '这台电脑') + '」？')) return;
    if (await saveHosts({ action: 'delete', id: h.id })) {
      if (S.cur === h.id) { S.view = 'list'; S.cur = null; }
      closeModal(); render();
    }
    return;
  }
  const name = modalRoot.querySelector('#f-name').value.trim();
  const addr = modalRoot.querySelector('#f-addr').value.trim();
  const remark = modalRoot.querySelector('#f-remark').value.trim();
  const err = modalRoot.querySelector('#f-err');
  if (!name) { err.textContent = '请填写名称'; return; }
  if (!/^[^:\s]+:\d{1,5}$/.test(addr)) { err.textContent = '地址格式应为 IP:端口，例如 192.168.1.100:17890'; return; }
  const req = S.modal.mode === 'edit'
    ? { action: 'update', host: { id: h.id, name, addr, remark } }
    : { action: 'add', host: { name, addr, remark } };
  if (await saveHosts(req)) {
    closeModal();
    render();
    poll();
  }
}

bootstrap();
