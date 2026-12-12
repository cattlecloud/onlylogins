#!/bin/sh
#
# Copyright (c) 2026 CattleCloud LLC
# SPDX-License-Identifier: AGPL-3.0
#
# This script configures the onlylogins service user and sets the global vault
# passphrase, sealing it to the TPM device on the host.

set -e

. /usr/share/debconf/confmodule

case "$1" in
    configure)
        # Create the dedicated onlylogins service user, once.
        if ! getent passwd onlylogins >/dev/null 2>&1; then
            adduser --system --group --no-create-home \
                --home /var/lib/onlylogins \
                --shell /usr/sbin/nologin onlylogins
        fi

        # Grant TPM access via the tss group, provided by the tpm-udev package.
        if getent group tss >/dev/null 2>&1 && \
                ! id -nG onlylogins 2>/dev/null | grep -qw tss; then
            usermod -aG tss onlylogins
        fi

        # Ensure the state directory exists and is owned by the service user.
        install -d -o onlylogins -g onlylogins -m 0700 /var/lib/onlylogins

        # Collect the global vault passphrase. It was normally already asked
        # during dpkg-preconfigure; prompt now if it was not.
        #
        # Only seal on a fresh install with no existing sealed vault. An
        # upgrade must never re-prompt or overwrite /etc/onlylogins/sealed;
        # doing so can make previously encrypted data unreadable. To
        # intentionally re-seal, remove the sealed blob and run
        # dpkg-reconfigure onlylogins.
        if [ ! -e /etc/onlylogins/sealed ]; then
            db_get onlylogins/vault-passphrase || true
            passphrase="$RET"

            if [ -z "$passphrase" ]; then
                db_input high onlylogins/vault-passphrase || true
                db_go || true
                db_get onlylogins/vault-passphrase || true
                passphrase="$RET"
            fi

            # Do not retain the passphrase in the debconf database while the
            # TPM operation runs.
            db_reset onlylogins/vault-passphrase || true
            db_stop

            if [ -n "$passphrase" ]; then
                if /usr/bin/onlylogins tpm devices | grep -q '/dev/tpmrm0'; then
                    if printf '%s' "$passphrase" | /usr/bin/onlylogins tpm seal \
                            --device /dev/tpmrm0 \
                            --output /etc/onlylogins/sealed; then
                        chown onlylogins:onlylogins /etc/onlylogins/sealed
                        chmod 0600 /etc/onlylogins/sealed
                        echo "onlylogins: vault passphrase sealed to TPM."
                    else
                        echo "onlylogins: WARNING: unable to seal the vault passphrase to the TPM." >&2
                        echo "onlylogins: the agent will not start until you seal it manually:" >&2
                        echo "onlylogins:   onlylogins tpm seal --device /dev/tpmrm0 --output /etc/onlylogins/sealed" >&2
                    fi
                else
                    echo "onlylogins: expected TPM device /dev/tpmrm0 not found." >&2
                    echo "onlylogins: the agent will not start until you seal it manually:" >&2
                    echo "onlylogins:   onlylogins tpm seal --device /dev/tpmrm0 --output /etc/onlylogins/sealed" >&2
                fi
            else
                echo "onlylogins: no vault passphrase provided; skipping TPM seal." >&2
                echo "onlylogins: seal it manually before starting the service:" >&2
                echo "onlylogins:   onlylogins tpm seal --device /dev/tpmrm0 --output /etc/onlylogins/sealed" >&2
            fi
        fi

        # Refresh systemd's copy of the unit; only meaningful on a live system.
        if [ -d /run/systemd/system ]; then
            systemctl --system daemon-reload >/dev/null || true

            # Enable on first install only. was-enabled honours an admin's
            # `systemctl disable` on upgrades instead of re-enabling.
            if deb-systemd-helper --quiet was-enabled onlylogins.service; then
                deb-systemd-helper enable onlylogins.service >/dev/null || true
            else
                deb-systemd-helper update-state onlylogins.service >/dev/null || true
            fi

            # Restart a running unit so it picks up the new binary after an
            # upgrade or reconfigure. A stopped unit stays stopped.
            if [ -n "${2:-}" ]; then
                deb-systemd-invoke try-restart onlylogins.service >/dev/null || true
            fi
        fi
    ;;

    abort-upgrade|abort-remove|abort-deconfigure)
        exit 0
    ;;

    *)
        echo "postinst called with unknown argument \`$1'" >&2
        exit 1
    ;;
esac

exit 0
