// HardCheck frontend helpers. Everything works without JS; this only adds
// copy buttons and "paste anywhere / drop a file" on the check form.
(() => {
  'use strict';

  async function copyText(text) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fallback for plain http or old browsers.
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.setAttribute('readonly', '');
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      let ok = false;
      try { ok = document.execCommand('copy'); } catch { ok = false; }
      ta.remove();
      return ok;
    }
  }

  function flash(btn, text) {
    const label = btn.dataset.label || btn.textContent;
    btn.dataset.label = label;
    btn.textContent = text;
    clearTimeout(btn.flashTimer);
    btn.flashTimer = setTimeout(() => { btn.textContent = label; }, 2000);
  }

  // <button data-copy="#selector"> copies the value or text of the target.
  document.addEventListener('click', async (e) => {
    const btn = e.target.closest('[data-copy]');
    if (!btn) return;
    const el = document.querySelector(btn.dataset.copy);
    if (!el) return;
    const text = 'value' in el ? el.value : el.textContent;
    flash(btn, (await copyText(text.trim())) ? 'Скопировано' : 'Не вышло, скопируй вручную');
  });

  const form = document.getElementById('submit-form');
  if (!form) return;
  const area = form.querySelector('textarea');
  const file = form.querySelector('input[type=file]');
  const submitBtn = form.querySelector('button[type=submit]');
  const looksLikeReport = (t) => /"cpu"\s*:/.test(t || '');

  function send() {
    submitBtn.disabled = true;
    submitBtn.textContent = 'Проверяю…';
    form.requestSubmit ? form.requestSubmit() : form.submit();
  }

  // Ctrl+V anywhere on the page.
  document.addEventListener('paste', (e) => {
    if (e.target === area) return;
    const text = e.clipboardData && e.clipboardData.getData('text');
    if (looksLikeReport(text)) {
      e.preventDefault();
      area.value = text;
      send();
    }
  });

  // Paste into the field submits once the JSON looks complete.
  area.addEventListener('paste', () => {
    setTimeout(() => {
      const t = area.value.trim();
      if (looksLikeReport(t) && t.endsWith('}')) send();
    }, 0);
  });

  file.addEventListener('change', () => { if (file.files.length) send(); });

  // Drop a hardcheck-report.json anywhere on the page.
  addEventListener('dragover', (e) => { e.preventDefault(); area.classList.add('over'); });
  addEventListener('dragleave', (e) => { if (!e.relatedTarget) area.classList.remove('over'); });
  addEventListener('drop', (e) => {
    e.preventDefault();
    area.classList.remove('over');
    if (e.dataTransfer && e.dataTransfer.files.length) {
      file.files = e.dataTransfer.files;
      send();
    }
  });

  form.addEventListener('submit', () => { submitBtn.disabled = true; submitBtn.textContent = 'Проверяю…'; });
})();
