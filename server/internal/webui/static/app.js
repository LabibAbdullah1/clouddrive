// Main application wiring & view rendering.
function closeDrawer() {
  const dr = $('sidebar-drawer');
  const bd = $('drawer-backdrop');
  const tg = $('menu-toggle');
  if (dr) dr.classList.remove('open');
  if (bd) bd.classList.remove('open');
  if (tg) tg.setAttribute('aria-expanded', 'false');
}

function toggleDrawer() {
  const dr = $('sidebar-drawer');
  const bd = $('drawer-backdrop');
  const tg = $('menu-toggle');
  if (!dr || !bd) return;
  const open = !dr.classList.contains('open');
  dr.classList.toggle('open', open);
  bd.classList.toggle('open', open);
  if (tg) tg.setAttribute('aria-expanded', String(open));
}

if ($('menu-toggle')) $('menu-toggle').onclick = toggleDrawer;
if ($('drawer-backdrop')) $('drawer-backdrop').onclick = closeDrawer;
document.addEventListener('keydown', e => { if (e.key === 'Escape') closeDrawer(); });

function setTab(tab) {
  state.tab = tab;
  document.querySelectorAll('[data-tab]').forEach(b => {
    b.classList.toggle('active', b.dataset.tab === tab);
  });
  closeDrawer();
  render();
}

document.querySelectorAll('[data-tab]').forEach(btn => {
  btn.onclick = () => setTab(btn.dataset.tab);
});

$('login-form').onsubmit = async e => {
  e.preventDefault();
  $('login-err').classList.add('hidden');
  $('login-btn').disabled = true;
  try {
    const res = await apiFetch('/api/v1/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        username: $('u').value.trim(),
        password: $('p').value,
        client_id: state.clientId,
        device_name: 'Web Browser',
      }),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data?.error?.message || 'Login gagal. Periksa username dan password.');
    state.token = data.access_token;
    localStorage.setItem('cd_token', state.token);
    showView(true);
    await refreshAll();
  } catch (err) {
    $('login-err').textContent = err.message;
    $('login-err').classList.remove('hidden');
  } finally {
    $('login-btn').disabled = false;
  }
};

const handleLogout = async () => {
  closeDrawer();
  try { await apiFetch('/api/v1/auth/logout', { method: 'POST' }); } catch {}
  logout();
};
$('logout-btn').onclick = handleLogout;
$('refresh-btn').onclick = () => refreshAll();
$('search').oninput = () => render();
$('new-btn').onclick = openNewModal;
$('mobile-new-btn').onclick = openNewModal;
$('upload-btn').onclick = () => $('file-input').click();
$('mobile-upload-btn').onclick = () => $('file-input').click();
$('file-input').onchange = e => uploadFiles(e.target.files);

const dz = $('drop-zone');
dz.addEventListener('dragover', e => { e.preventDefault(); dz.classList.add('drop-active'); });
dz.addEventListener('dragleave', () => dz.classList.remove('drop-active'));
dz.addEventListener('drop', e => {
  e.preventDefault();
  dz.classList.remove('drop-active');
  if (state.tab === 'files' && e.dataTransfer.files.length) uploadFiles(e.dataTransfer.files);
});

async function uploadFiles(fileList) {
  let ok = 0;
  for (const f of fileList) {
    const fd = new FormData();
    fd.append('file', f);
    fd.append('path', state.cwd);
    try {
      const res = await apiFetch('/api/v1/files/upload', { method: 'POST', body: fd });
      if (res.ok) ok++;
      else toast('Gagal mengunggah ' + f.name);
    } catch (err) {
      toast(err.message);
    }
  }
  $('file-input').value = '';
  if (ok > 0) toast(ok + ' file berhasil diunggah.');
  await refreshAll();
}

function updateQuotaUI(q) {
  const pct = q.total_bytes ? Math.min(100, Math.round((q.used_bytes / q.total_bytes) * 100)) : 0;
  const text = `${fmtBytes(q.free_bytes)} bebas dari ${fmtBytes(q.total_bytes)}`;
  ['quota-fill', 'mobile-quota-fill'].forEach(id => { const el = $(id); if (el) el.style.width = pct + '%'; });
  ['quota-text', 'mobile-quota-text'].forEach(id => { const el = $(id); if (el) el.textContent = text; });
}

async function refreshAll() {
  state.loading = true;
  render();
  try {
    const [fRes, tRes, sRes, qRes] = await Promise.all([
      apiFetch('/api/v1/files'),
      apiFetch('/api/v1/files/trash'),
      apiFetch('/api/v1/shares'),
      apiFetch('/api/v1/storage/quota'),
    ]);
    if (fRes.ok) state.files = (await fRes.json()).files || [];
    if (tRes.ok) state.trash = (await tRes.json()).files || [];
    if (sRes.ok) state.shares = (await sRes.json()).shares || [];
    if (qRes.ok) updateQuotaUI(await qRes.json());
  } catch (err) {
    toast(err.message);
  } finally {
    state.loading = false;
    render();
  }
}

function renderBreadcrumbs() {
  const bc = $('breadcrumbs');
  if (state.tab === 'trash') { bc.innerHTML = '<span>Trash</span>'; return; }
  if (state.tab === 'shares') { bc.innerHTML = '<span>Shared Links</span>'; return; }
  let html = `<button class="crumb-btn" data-path="" type="button">CloudDrive</button>`;
  if (state.cwd) {
    let acc = '';
    for (const part of state.cwd.split('/')) {
      acc = acc ? acc + '/' + part : part;
      html += `<span class="crumb-sep">/</span><button class="crumb-btn" data-path="${esc(acc)}" type="button">${esc(part)}</button>`;
    }
  }
  bc.innerHTML = html;
  bc.querySelectorAll('button').forEach(b => b.onclick = () => { state.cwd = b.dataset.path; render(); });
}

function renderStateRow(colspan, title, desc, actionHTML = '') {
  return `<tr><td colspan="${colspan}"><div class="state-box"><strong>${esc(title)}</strong>${esc(desc)}${actionHTML}</div></td></tr>`;
}

function render() {
  renderBreadcrumbs();
  const q = $('search').value.trim().toLowerCase();
  const thead = $('thead');
  const tbody = $('tbody');

  if (state.loading) {
    thead.innerHTML = '';
    tbody.innerHTML = renderStateRow(4, 'Memuat data...', 'Mengambil daftar file dari server.');
    return;
  }

  if (state.tab === 'files') {
    thead.innerHTML = '<tr><th>Nama</th><th>Ukuran</th><th style="text-align:right">Aksi</th></tr>';
    const prefix = state.cwd ? state.cwd + '/' : '';
    const folders = new Set();
    const filesHere = [];
    for (const f of state.files) {
      if (q) {
        if (!f.rel_path.endsWith('/.keep') && f.rel_path !== '.keep' && f.rel_path.toLowerCase().includes(q)) filesHere.push(f);
        continue;
      }
      if (!f.rel_path.startsWith(prefix)) continue;
      const rest = f.rel_path.slice(prefix.length);
      const slash = rest.indexOf('/');
      if (slash >= 0) folders.add(rest.slice(0, slash));
      else if (rest !== '.keep') filesHere.push(f);
    }
    const rows = [];
    for (const name of [...folders].sort()) {
      const next = prefix + name;
      rows.push(`<tr>
        <td><div class="name-cell">${ICONS.folder}<button class="item-link" data-folder="${esc(next)}" type="button">${esc(name)}</button></div></td>
        <td class="size-cell">Folder</td>
        <td class="actions-cell"><div class="row-actions">
          <button class="btn btn-sm" data-folder="${esc(next)}" type="button">${ICONS.eye}<span>Buka</span></button>
          <button class="btn btn-sm btn-primary" onclick="openShareFolder('${esc(next)}')" type="button">${ICONS.share}<span>Share</span></button>
        </div></td>
      </tr>`);
    }
    for (const f of filesHere) {
      const display = q ? f.rel_path : f.rel_path.slice(prefix.length);
      rows.push(`<tr>
        <td><div class="name-cell">${iconForFile(f.rel_path)}<button class="item-link" onclick="openViewer('${esc(f.file_id)}','${esc(f.rel_path)}',${f.version})" type="button">${esc(display)}</button></div></td>
        <td class="size-cell">${fmtBytes(f.size_bytes)}</td>
        <td class="actions-cell"><div class="row-actions">
          <button class="btn btn-sm" onclick="openViewer('${esc(f.file_id)}','${esc(f.rel_path)}',${f.version})" type="button">${ICONS.eye}<span>Buka</span></button>
          <button class="btn btn-sm" onclick="downloadFile('${esc(f.file_id)}','${esc(display)}')" type="button">${ICONS.download}<span>Unduh</span></button>
          <button class="btn btn-sm" onclick="renameFile('${esc(f.file_id)}','${esc(f.rel_path)}',${f.version})" type="button">${ICONS.edit}<span>Rename</span></button>
          <button class="btn btn-sm btn-primary" onclick="openShare('${esc(f.file_id)}','${esc(f.rel_path)}')" type="button">${ICONS.share}<span>Share</span></button>
          <button class="btn btn-sm btn-danger" onclick="deleteFile('${esc(f.file_id)}',${f.version})" type="button">${ICONS.trash}<span>Hapus</span></button>
        </div></td>
      </tr>`);
    }
    if (!rows.length) {
      tbody.innerHTML = q
        ? renderStateRow(3, 'Tidak ada hasil', `Tidak ditemukan file yang cocok dengan "${q}".`, '<div><button class="btn" type="button" onclick="resetSearch()">Reset Pencarian</button></div>')
        : renderStateRow(3, 'Folder ini kosong', 'Unggah file atau buat item baru untuk mulai menyimpan di server.', `<div><button class="btn btn-primary" type="button" onclick="document.getElementById('file-input').click()">${ICONS.upload}<span>Upload File</span></button></div>`);
    } else {
      tbody.innerHTML = rows.join('');
    }
    tbody.querySelectorAll('[data-folder]').forEach(b => b.onclick = () => { state.cwd = b.dataset.folder; render(); });
  } else if (state.tab === 'trash') {
    thead.innerHTML = '<tr><th>Nama</th><th>Ukuran</th><th style="text-align:right">Aksi</th></tr>';
    const items = state.trash.filter(f => !q || f.rel_path.toLowerCase().includes(q));
    tbody.innerHTML = items.length ? items.map(f => `<tr>
      <td><div class="name-cell">${ICONS.trash}<span>${esc(f.rel_path)}</span></div></td>
      <td class="size-cell">${fmtBytes(f.size_bytes)}</td>
      <td class="actions-cell"><div class="row-actions">
        <button class="btn btn-sm btn-primary" onclick="restoreFile('${esc(f.file_id)}')" type="button">${ICONS.refresh}<span>Restore</span></button>
        <button class="btn btn-sm btn-danger" onclick="purgeFile('${esc(f.file_id)}')" type="button">${ICONS.trash}<span>Hapus Permanen</span></button>
      </div></td>
    </tr>`).join('') : renderStateRow(3, 'Trash kosong', 'File yang dihapus disimpan sementara di sini selama 30 hari.');
  } else {
    thead.innerHTML = '<tr><th>File / Folder</th><th>Akses</th><th>Download</th><th style="text-align:right">Aksi</th></tr>';
    const items = state.shares.filter(s => !q || s.rel_path.toLowerCase().includes(q));
    tbody.innerHTML = items.length ? items.map(s => {
      const fullUrl = s.share_path ? (location.origin + s.share_path) : '';
      const isEd = s.permission === 'editor';
      return `<tr>
        <td><div class="name-cell">${s.is_folder ? ICONS.folder : ICONS.link}<span>${esc(s.rel_path)}${s.is_folder ? ' (Folder)' : ''}</span>${s.has_password ? ICONS.lock : ''}</div></td>
        <td class="size-cell"><span class="badge-perm ${isEd ? 'editor' : ''}">${isEd ? 'Editor' : 'Viewer'}</span></td>
        <td class="size-cell">${s.download_count}x</td>
        <td class="actions-cell"><div class="row-actions">
          ${fullUrl ? `<a class="btn btn-sm" href="${esc(fullUrl)}" target="_blank" rel="noopener">${ICONS.eye}<span>Buka</span></a>` : ''}
          ${fullUrl ? `<button class="btn btn-sm" onclick="copyShareUrl('${esc(fullUrl)}')" type="button">${ICONS.copy}<span>Salin</span></button>` : ''}
          <button class="btn btn-sm" onclick="openManageShare('${esc(s.share_id)}','${esc(s.rel_path)}','${esc(s.permission)}')" type="button">${ICONS.settings}<span>Kelola</span></button>
          <button class="btn btn-sm btn-danger" onclick="revokeShare('${esc(s.share_id)}')" type="button">${ICONS.trash}<span>Revoke</span></button>
        </div></td>
      </tr>`;
    }).join('') : renderStateRow(4, 'Belum ada link aktif', 'Pilih file atau folder di menu Files lalu tekan Share untuk membuat tautan berbagi.');
  }
}

window.resetSearch = () => { $('search').value = ''; render(); };
window.copyShareUrl = async u => { await navigator.clipboard.writeText(u); toast('Link disalin ke clipboard.'); };

window.downloadFile = async (id, name) => {
  const res = await apiFetch('/api/v1/files/download?file_id=' + encodeURIComponent(id));
  if (!res.ok) return toast('Gagal mengunduh file.');
  const blob = await res.blob();
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = name.split('/').pop();
  a.click();
  URL.revokeObjectURL(a.href);
};

window.renameFile = async (id, oldPath, ver) => {
  const next = await askPrompt('Ganti Nama File', 'Nama atau path baru', oldPath);
  if (!next || next === oldPath) return;
  const res = await apiFetch('/api/v1/files/rename', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ file_id: id, new_rel_path: next, base_version: ver }),
  });
  if (res.ok) { toast('Nama file diperbarui.'); await refreshAll(); }
  else toast('Gagal mengubah nama file.');
};

window.deleteFile = async (id, ver) => {
  const ok = await askConfirm('Hapus File', 'Pindahkan file ini ke Trash? File tetap tersimpan 30 hari dan bisa dipulihkan.', 'Hapus');
  if (!ok) return;
  const res = await apiFetch(`/api/v1/files/${encodeURIComponent(id)}?base_version=${ver}`, { method: 'DELETE' });
  if (res.ok) { toast('File dipindahkan ke Trash.'); await refreshAll(); }
  else toast('Gagal menghapus file.');
};

window.restoreFile = async id => {
  const res = await apiFetch(`/api/v1/files/${encodeURIComponent(id)}/restore`, { method: 'POST' });
  if (res.ok) { toast('File dipulihkan.'); await refreshAll(); }
  else toast('Gagal memulihkan file.');
};

window.purgeFile = async id => {
  const ok = await askConfirm('Hapus Permanen', 'File ini akan dihapus permanen dan tidak dapat dipulihkan.', 'Hapus Permanen');
  if (!ok) return;
  const res = await apiFetch(`/api/v1/files/${encodeURIComponent(id)}/purge`, { method: 'DELETE' });
  if (res.ok) { toast('File dihapus permanen.'); await refreshAll(); }
  else toast('Gagal menghapus permanen.');
};

window.revokeShare = async id => {
  const ok = await askConfirm('Matikan Link Berbagi', 'Penerima tidak akan bisa membuka tautan ini lagi.', 'Revoke');
  if (!ok) return;
  const res = await apiFetch(`/api/v1/shares/${encodeURIComponent(id)}`, { method: 'DELETE' });
  if (res.ok) { toast('Link berbagi dimatikan.'); await refreshAll(); }
  else toast('Gagal mematikan link.');
};

if (state.token) {
  showView(true);
  refreshAll().catch(() => {});
} else {
  showView(false);
}
