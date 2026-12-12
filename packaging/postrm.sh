#!/bin/sh
#
# Copyright (c) 2026 CattleCloud LLC
# SPDX-License-Identifier: AGPL-3.0

set -e

case "$1" in
    remove)
        # The unit file is gone; let systemd forget it.
        if [ -d /run/systemd/system ]; then
            systemctl --system daemon-reload >/dev/null || true
        fi
    ;;

    purge)
        # Drop debconf state, including any cached passphrase.
        if [ -e /usr/share/debconf/confmodule ]; then
            . /usr/share/debconf/confmodule
            db_purge || true
            db_stop
        fi

        # The sealed passphrase is not a conffile, so dpkg leaves it behind.
        rm -f /etc/onlylogins/sealed
        rmdir /etc/onlylogins 2>/dev/null || true

        # Purge is destructive: remove the credential database and snapshots.
        rm -rf /var/lib/onlylogins

        # Remove the service user and group created by postinst.
        if getent passwd onlylogins >/dev/null 2>&1; then
            deluser --system onlylogins >/dev/null || true
        fi
        if getent group onlylogins >/dev/null 2>&1; then
            delgroup --system onlylogins >/dev/null || true
        fi

        # Clear deb-systemd-helper enabled/masked state.
        if [ -x /usr/bin/deb-systemd-helper ]; then
            deb-systemd-helper purge onlylogins.service >/dev/null || true
        fi
    ;;

    upgrade|failed-upgrade|abort-install|abort-upgrade|disappear)
        # Nothing to do.
    ;;

    *)
        echo "postrm called with unknown argument \`$1'" >&2
        exit 1
    ;;
esac

exit 0
