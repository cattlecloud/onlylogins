// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package main

import (
	"os"

	"cattlecloud.net/go/babycli"
	"cattlecloud.net/onlylogins/pkg/commands"
)

func main() {
	args := babycli.Arguments()
	rc := commands.Invoke(args)
	os.Exit(rc)
}
