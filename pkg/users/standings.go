// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package users

type Standing int

const (
	Normal    Standing = 1
	Admin     Standing = 2
	Moderator Standing = 3
	Banned    Standing = 4
	Sentinel  Standing = 5
)

func (s Standing) String() string {
	switch s {
	case Normal:
		return "Normal"
	case Admin:
		return "Admin"
	case Moderator:
		return "Moderator"
	case Banned:
		return "Banned"
	case Sentinel:
		return "Sentinel"
	default:
		panic("users: not a standing")
	}
}

// Moderator reports whether the standing corresponds with Admin or Moderator.
func (s Standing) Moderator() bool {
	switch s {
	case Admin, Moderator:
		return true
	default:
		return false
	}
}
