// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

// document.js implements the document-page-specific client-side interactions:
//
//   Note: reveals a note's content in place. This is intentionally one-way
//         (no Hide, no Copy).
//
//   Secret input: password fields are masked with CSS instead of using
//         type="password", so that the browser never treats the value as a
//         credential for this site. The toggle reveals what was typed, and
//         the generate button asks the server for a random password and then
//         focuses and selects the filled field.
//
// Copy / Show / Hide of stored secret rows is handled by secrets.js, shared
// with the folder page.
(function () {
  'use strict';

  const SHOW_ICON = '/ui/images/show.svg';
  const HIDE_ICON = '/ui/images/hide.svg';

  // secretInputFor finds the masked input belonging to the button's form.
  const secretInputFor = (button) => button.closest('form')?.querySelector('.secret-input') ?? null;

  // Toggle: show or hide the contents of a masked secret input.
  const handleSecretToggle = (target) => {
    const toggle = target.closest('.secret-toggle-btn');
    if (!toggle) {
      return false;
    }

    const input = secretInputFor(toggle);
    if (!input) {
      return false;
    }

    const revealed = input.classList.toggle('revealed');
    const img = toggle.querySelector('img');
    if (img) {
      img.src = revealed ? HIDE_ICON : SHOW_ICON;
      img.alt = revealed ? 'Hide' : 'Show';
    }
    toggle.title = revealed ? 'Hide' : 'Show';
    toggle.setAttribute('aria-label', revealed ? 'Hide password' : 'Show password');
    return true;
  };

  const handleNoteReveal = (target) => {
    if (!target.matches('.note-reveal-btn')) {
      return false;
    }

    const area = target.closest('.note-area');
    if (!area) {
      return false;
    }

    const panel = area.querySelector('.note-panel');
    if (!panel) {
      return false;
    }

    const content = panel.querySelector('.note-content');
    if (!content) {
      return false;
    }

    const plaintext = panel.getAttribute('data-note') || '';
    content.textContent = plaintext;
    content.hidden = false;
    target.hidden = true;

    const actions = area.querySelector('.note-actions');
    if (actions) {
      actions.hidden = false;
    }
    return true;
  };

  document.addEventListener('click', (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }

    if (handleSecretToggle(target)) {
      return;
    }
    handleNoteReveal(target);
  });

  // After the server generates a password into the secret input, focus and
  // select it so it is immediately ready to reveal or copy.
  document.addEventListener('htmx:afterSwap', (event) => {
    const button = event.detail && event.detail.elt;
    if (!(button instanceof Element) || !button.classList.contains('secret-generate-btn')) {
      return;
    }

    const input = secretInputFor(button);
    if (input) {
      input.focus();
      input.select();
    }
  });
})();
