#!/bin/sh
#
# Copyright (c) 2026 Cattle Cloud LLC
# SPDX-License-Identifier: AGPL-3.0

set -e

case "$1" in
    remove|deconfigure)
        if [ -d /run/systemd/system ]; then
            deb-systemd-invoke stop onlylogins.service || true
            deb-systemd-invoke disable onlylogins.service || true
        fi
    ;;

    upgrade|failed-upgrade)
        # nothing to do; systemd restarts the unit after an upgrade
    ;;

    *)
        echo "prerm called with unknown argument \`$1'" >&2
        exit 1
    ;;
esac

exit 0
