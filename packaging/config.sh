#!/bin/sh
#
# Copyright (c) 2026 CattleCloud LLC
# SPDX-License-Identifier: AGPL-3.0

set -e

. /usr/share/debconf/confmodule

# Never prompt when a sealed vault already exists. Re-prompting during an
# upgrade and re-sealing could make previously encrypted data unreadable.
[ -e /etc/onlylogins/sealed ] && exit 0

db_input high onlylogins/vault-passphrase || true
db_go || true

# re-prompt while value is not a valid UUIDv4
while :; do
    db_get onlylogins/vault-passphrase
    passphrase="$RET"

    if [ -z "$passphrase" ]; then
        break
    fi

    if printf '%s' "$passphrase" | grep -Eq \
            '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'; then
        break
    fi

    db_fset onlylogins/vault-passphrase seen false
    db_input critical onlylogins/vault-passphrase || true
    db_go || true
done

exit 0
