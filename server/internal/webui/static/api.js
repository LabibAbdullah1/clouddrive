const state = {
  token: localStorage.getItem('cd_token') || '',
  clientId: localStorage.getItem('cd_client_id') || ('web-' + Math.random().toString(36).slice(2, 10)),
  tab: 'files',
  cwd: '',
  files: [],
  trash: [],
  shares: [],
  shareTarget: null,
  loading: false,
};
localStorage.setItem('cd_client_id', state.clientId);

const $ = id => document.getElementById(id);
const esc = s => String(s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));

function fmtBytes(b) {
  if (!b || b < 1024) return (b || 0) + ' B';
  const u = ['KB','MB','GB','TB'];
  let i = -1;
  do { b /= 1024; i++; } while (b >= 1024 && i < u.length - 1);
  return b.toFixed(1) + ' ' + u[i];
}

function fileExt(path) {
  const base = String(path || '').split('/').pop();
  if (base.startsWith('.') && base.indexOf('.', 1) === -1) return base.slice(1).toLowerCase();
  const dot = base.lastIndexOf('.');
  return dot >= 0 ? base.slice(dot + 1).toLowerCase() : '';
}

let toastTimer;
function toast(msg) {
  const el = $('toast');
  el.textContent = msg;
  el.classList.remove('hidden');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add('hidden'), 2800);
}

async function apiFetch(url, opts = {}) {
  const headers = Object.assign({}, opts.headers || {});
  if (state.token) {
    headers['Authorization'] = 'Bearer ' + state.token;
    headers['X-Client-ID'] = state.clientId;
  }
  const res = await fetch(url, Object.assign({}, opts, { headers }));
  if (res.status === 401 && url !== '/api/v1/auth/login') {
    logout();
    throw new Error('Sesi berakhir. Silakan login ulang.');
  }
  return res;
}

function showView(loggedIn) {
  $('login-view').classList.toggle('hidden', loggedIn);
  $('app-view').classList.toggle('hidden', !loggedIn);
}

function logout() {
  state.token = '';
  localStorage.removeItem('cd_token');
  showView(false);
}
