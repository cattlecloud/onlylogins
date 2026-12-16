// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

// security.js implements the client-side interactions for the security page,
// currently copying the manual TOTP enrollment secret to the clipboard.
//
//   Copy: writes the manual secret to the system clipboard, briefly swapping
//         the copy icon for a checkmark on success.
(function () {
  'use strict';

  const COPY_FEEDBACK_MS = 1500;
  const COPY_ICON = '/ui/images/copy.svg';
  const CHECK_ICON = '/ui/images/check.svg';

  const setImg = (button, src, alt) => {
    const img = button.querySelector('img');
    if (img) {
      img.src = src;
      img.alt = alt;
    }
  };

  const withTitle = (button, title, ms) => {
    const previous = button.title;
    button.title = title;
    setTimeout(() => {
      button.title = previous;
    }, ms);
  };

  const copyToClipboard = (button, value, ms) => {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(value).then(
        () => {
          setImg(button, CHECK_ICON, 'Copied!');
          button.title = 'Copied!';
          setTimeout(() => {
            setImg(button, COPY_ICON, 'Copy secret');
            button.title = 'Copy secret';
          }, ms);
        },
        () => withTitle(button, 'Copy failed', ms)
      );
    } else {
      withTitle(button, 'Copy unsupported', ms);
    }
  };

  document.addEventListener('click', (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }

    const copyBtn = target.closest('.security-copy-btn');
    if (!copyBtn) {
      return;
    }

    const container = copyBtn.closest('.manual-secret');
    const valueEl = container && container.querySelector('.manual-secret-value');
    if (!valueEl) {
      return;
    }

    const value = (valueEl.textContent || '').trim();
    if (!value) {
      return;
    }

    copyToClipboard(copyBtn, value, COPY_FEEDBACK_MS);
  });
})();
