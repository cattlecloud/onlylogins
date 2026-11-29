// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

// generate.js implements the client-side interactions for the password
// generator tool: copying the generated password to the clipboard, and
// toggling the masked display on and off.
(function () {
  'use strict';

  const COPY_FEEDBACK_MS = 1500;
  const COPY_ICON = '/ui/images/copy.svg';
  const CHECK_ICON = '/ui/images/check.svg';
  const SHOW_ICON = '/ui/images/show.svg';
  const HIDE_ICON = '/ui/images/hide.svg';
  const MASK_MAX = 16;

  const maskFor = (plaintext) => {
    let count = [...plaintext].length;
    if (count > MASK_MAX) {
      count = MASK_MAX;
    }
    return '\u2022'.repeat(count);
  };

  const setImg = (button, src, alt) => {
    const img = button.querySelector('img');
    if (img) {
      img.src = src;
      img.alt = alt;
    }
  };

  const copyToClipboard = (button, value, ms) => {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(value).then(
        () => {
          setImg(button, CHECK_ICON, 'Copied!');
          setTimeout(() => setImg(button, COPY_ICON, 'Copy'), ms);
        },
        () => {
          button.title = 'Copy failed';
        }
      );
    } else {
      button.title = 'Copy unsupported';
    }
  };

  document.addEventListener('click', (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }

    const row = target.closest('.generated');
    if (!row) {
      return;
    }

    const valueEl = row.querySelector('.generate-value');
    const plaintext = row.getAttribute('data-password') || '';

    const copyBtn = target.closest('.generate-copy-btn');
    if (copyBtn) {
      copyToClipboard(copyBtn, plaintext, COPY_FEEDBACK_MS);
      return;
    }

    if (!valueEl) {
      return;
    }

    const showBtn = target.closest('.generate-show-btn');
    const hideBtn = target.closest('.generate-hide-btn');

    if (showBtn) {
      valueEl.textContent = plaintext;
      setImg(showBtn, HIDE_ICON, 'Hide');
      showBtn.title = 'Hide';
      showBtn.classList.remove('generate-show-btn');
      showBtn.classList.add('generate-hide-btn');
    } else if (hideBtn) {
      valueEl.textContent = maskFor(plaintext);
      setImg(hideBtn, SHOW_ICON, 'Show');
      hideBtn.title = 'Show';
      hideBtn.classList.remove('generate-hide-btn');
      hideBtn.classList.add('generate-show-btn');
    }
  });
})();
