// Custom dialogs (confirm, prompt, new item, share, manage share, viewer/editor).
let confirmResolve = null;
function askConfirm(title, message, okLabel = 'Lanjutkan', danger = true) {
  $('confirm-title').textContent = title;
  $('confirm-msg').textContent = message;
  $('confirm-ok').textContent = okLabel;
  $('confirm-ok').className = danger ? 'btn btn-danger' : 'btn btn-primary';
  $('confirm-modal').classList.remove('hidden');
  return new Promise(resolve => { confirmResolve = resolve; });
}
const closeConfirm = val => {
  $('confirm-modal').classList.add('hidden');
  if (confirmResolve) { const r = confirmResolve; confirmResolve = null; r(val); }
};
$('confirm-cancel').onclick = () => closeConfirm(false);
$('confirm-ok').onclick = () => closeConfirm(true);
$('confirm-modal').onclick = e => { if (e.target === $('confirm-modal')) closeConfirm(false); };

let promptResolve = null;
function askPrompt(title, label, initialValue) {
  $('prompt-title').textContent = title;
  $('prompt-label').textContent = label;
  $('prompt-input').value = initialValue || '';
  $('prompt-modal').classList.remove('hidden');
  setTimeout(() => { $('prompt-input').focus(); $('prompt-input').select(); }, 20);
  return new Promise(resolve => { promptResolve = resolve; });
}
const closePrompt = val => {
  $('prompt-modal').classList.add('hidden');
  if (promptResolve) { const r = promptResolve; promptResolve = null; r(val); }
};
$('prompt-cancel').onclick = () => closePrompt(null);
$('prompt-ok').onclick = () => closePrompt($('prompt-input').value.trim());
$('prompt-input').onkeydown = e => { if (e.key === 'Enter') closePrompt($('prompt-input').value.trim()); };
$('prompt-modal').onclick = e => { if (e.target === $('prompt-modal')) closePrompt(null); };

// New file / folder modal
const closeNew = () => $('new-modal').classList.add('hidden');
function openNewModal() {
  $('new-name').value = '';
  $('new-modal').classList.remove('hidden');
  setTimeout(() => $('new-name').focus(), 20);
}
$('new-close').onclick = closeNew;
$('new-modal').onclick = e => { if (e.target === $('new-modal')) closeNew(); };
$('new-create').onclick = async () => {
  const kind = $('new-type').value;
  const name = $('new-name').value.trim().replace(/^\/+|\/+$/g, '');
  if (!name) return toast('Masukkan nama terlebih dahulu.');
  const base = state.cwd ? state.cwd + '/' : '';
  const relPath = kind === 'folder' ? base + name + '/.keep' : base + name;
  const res = await apiFetch('/api/v1/files/create', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ rel_path: relPath, content: '' }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    return toast(err?.error?.message || 'Gagal membuat item baru.');
  }
  const data = await res.json();
  closeNew();
  await refreshAll();
  if (kind === 'file') openViewer(data.file_id, data.rel_path, data.version);
  else toast('Folder berhasil dibuat.');
};

// Share modal
const closeShare = () => $('share-modal').classList.add('hidden');
window.openShare = (id, path) => {
  state.shareTarget = { file_id: id };
  $('share-file-name').textContent = path;
  $('share-perm').value = 'viewer';
  $('share-pw').value = '';
  $('share-out').classList.add('hidden');
  $('share-modal').classList.remove('hidden');
};
window.openShareFolder = path => {
  state.shareTarget = { folder_path: path };
  $('share-file-name').textContent = 'Folder: ' + path;
  $('share-perm').value = 'viewer';
  $('share-pw').value = '';
  $('share-out').classList.add('hidden');
  $('share-modal').classList.remove('hidden');
};
$('share-close').onclick = closeShare;
$('share-modal').onclick = e => { if (e.target === $('share-modal')) closeShare(); };
$('share-create').onclick = async () => {
  const perm = $('share-perm').value;
  const payload = Object.assign({}, state.shareTarget, {
    expires_in_hours: parseInt($('share-exp').value, 10),
    password: $('share-pw').value,
    permission: perm,
    allow_upload: Boolean(state.shareTarget?.folder_path && perm === 'editor'),
  });
  const res = await apiFetch('/api/v1/shares', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok) return toast('Gagal membuat share link.');
  const data = await res.json();
  const full = location.origin + data.share_path;
  $('share-out').innerHTML = `Link siap dibagikan:<br><strong>${esc(full)}</strong><br><button class="btn btn-sm" type="button" id="copy-share-btn">${ICONS.copy}<span>Salin Link</span></button>`;
  $('copy-share-btn').onclick = async () => {
    await navigator.clipboard.writeText(full);
    toast('Link disalin ke clipboard.');
  };
  $('share-out').classList.remove('hidden');
  await refreshAll();
};

// Manage share modal
let manageShareId = '';
const closeManage = () => $('manage-share-modal').classList.add('hidden');
window.openManageShare = (id, path, perm) => {
  manageShareId = id;
  $('manage-share-name').textContent = path;
  $('manage-perm').value = perm === 'editor' ? 'editor' : 'viewer';
  $('manage-pw').value = '';
  $('manage-rm-pw').checked = false;
  $('manage-share-modal').classList.remove('hidden');
};
$('manage-close').onclick = closeManage;
$('manage-share-modal').onclick = e => { if (e.target === $('manage-share-modal')) closeManage(); };
$('manage-save').onclick = async () => {
  const res = await apiFetch('/api/v1/shares/' + encodeURIComponent(manageShareId), {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      permission: $('manage-perm').value,
      password: $('manage-pw').value,
      remove_password: $('manage-rm-pw').checked,
    }),
  });
  if (res.ok) { closeManage(); toast('Pengaturan link diperbarui.'); await refreshAll(); }
  else toast('Gagal memperbarui link.');
};

// Multi-format viewer & text editor modal
let viewerState = { id: '', path: '', version: 0, blobUrl: '' };
const imgExts = new Set(['png','jpg','jpeg','gif','webp','bmp','ico']);
const vidExts = new Set(['mp4','webm','mov']);
const audExts = new Set(['mp3','wav','ogg','m4a']);
const textExts = new Set(['txt','md','json','yaml','yml','env','csv','html','htm','css','js','ts','go','py','php','sql','log','xml','ini','conf','sh','ps1','bat','gitignore','htaccess']);

function closeViewer() {
  if (viewerState.blobUrl) { URL.revokeObjectURL(viewerState.blobUrl); viewerState.blobUrl = ''; }
  $('viewer-body').innerHTML = '';
  $('viewer-save').classList.add('hidden');
  $('viewer-modal').classList.add('hidden');
}
$('viewer-close').onclick = closeViewer;
$('viewer-modal').onclick = e => { if (e.target === $('viewer-modal')) closeViewer(); };
$('viewer-dl').onclick = () => downloadFile(viewerState.id, viewerState.path);

async function saveViewerContent() {
  const ta = $('viewer-editor');
  if (!ta) return;
  const res = await apiFetch(`/api/v1/files/${encodeURIComponent(viewerState.id)}/content`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content: ta.value, base_version: viewerState.version }),
  });
  if (!res.ok) {
    const err = await res.json().catch(() => ({}));
    return toast(err?.error?.message || 'Gagal menyimpan file.');
  }
  const data = await res.json();
  viewerState.version = data.version;
  toast('Perubahan disimpan.');
  await refreshAll();
}
$('viewer-save').onclick = saveViewerContent;

window.openViewer = async (id, path, ver) => {
  closeViewer();
  viewerState = { id, path, version: ver, blobUrl: '' };
  $('viewer-title').textContent = path.split('/').pop();
  $('viewer-body').innerHTML = '<div class="state-box">Memuat preview...</div>';
  $('viewer-modal').classList.remove('hidden');

  const ext = fileExt(path);
  try {
    if (ext === 'docx') {
      const res = await apiFetch(`/api/v1/files/${encodeURIComponent(id)}/preview-docx`);
      if (!res.ok) throw new Error('Gagal membaca preview .docx');
      const data = await res.json();
      $('viewer-body').innerHTML = `<div class="modal-desc">Mode baca saja (hosting). Tekan Download untuk mengedit penuh di Word.</div><div class="docx-text">${esc(data.text || '(Dokumen kosong)')}</div>`;
      return;
    }
    if (imgExts.has(ext) || ext === 'pdf' || vidExts.has(ext) || audExts.has(ext)) {
      const res = await apiFetch(`/api/v1/files/download?file_id=${encodeURIComponent(id)}&inline=1`);
      if (!res.ok) throw new Error('Gagal memuat file');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      viewerState.blobUrl = url;
      if (imgExts.has(ext)) $('viewer-body').innerHTML = `<img class="preview-media" src="${url}" alt="${esc(path)}">`;
      else if (ext === 'pdf') $('viewer-body').innerHTML = `<iframe class="preview-frame" src="${url}" title="${esc(path)}"></iframe>`;
      else if (vidExts.has(ext)) $('viewer-body').innerHTML = `<video class="preview-media" controls src="${url}"></video>`;
      else $('viewer-body').innerHTML = `<audio style="width:100%" controls src="${url}"></audio>`;
      return;
    }
    if (textExts.has(ext) || !ext) {
      const res = await apiFetch(`/api/v1/files/download?file_id=${encodeURIComponent(id)}`);
      if (!res.ok) throw new Error('Gagal membuka file teks');
      const text = await res.text();
      $('viewer-body').innerHTML = `<textarea id="viewer-editor" class="editor-area" spellcheck="false"></textarea>`;
      $('viewer-editor').value = text;
      $('viewer-save').classList.remove('hidden');
      $('viewer-editor').focus();
      return;
    }
    $('viewer-body').innerHTML = '<div class="state-box"><strong>Format tidak didukung untuk preview</strong>Tekan tombol Download di atas untuk membuka file di perangkat Anda.</div>';
  } catch (err) {
    $('viewer-body').innerHTML = `<div class="state-box"><strong>Tidak dapat memuat preview</strong>${esc(err.message)}</div>`;
  }
};

document.addEventListener('keydown', e => {
  if (e.key === 'Escape') { closeShare(); closeNew(); closeViewer(); closeManage(); closeConfirm(false); closePrompt(null); }
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's' && !$('viewer-modal').classList.contains('hidden') && !$('viewer-save').classList.contains('hidden')) {
    e.preventDefault();
    saveViewerContent();
  }
});
