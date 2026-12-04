// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package emails

import "oss.indeed.com/go/libemail"

func Null() libemail.Sender {
	return new(null)
}

type null struct {
	// do not send emails
}

func (n *null) Send(libemail.Message) error {
	// do nothing
	return nil
}
