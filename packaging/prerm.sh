#!/bin/sh
#
# Copyright (c) 2026 CattleCloud LLC
# SPDX-License-Identifier: AGPL-3.0

set -e

case "$1" in
    remove)
        if [ -d /run/systemd/system ]; then
            deb-systemd-invoke stop onlylogins.service >/dev/null || true
        fi
    ;;

    upgrade|deconfigure|failed-upgrade)
        # Leave the running service alone. postinst restarts a running unit
        # after the new files are installed.
    ;;

    *)
        echo "prerm called with unknown argument \`$1'" >&2
        exit 1
    ;;
esac

exit 0
