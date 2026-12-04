// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package emails

import (
	"errors"
	"testing"
	"time"

	"cattlecloud.net/go/scope"
	"github.com/VictoriaMetrics/metrics"
	"github.com/shoenig/test/must"
	"github.com/shoenig/test/wait"
	"oss.indeed.com/go/libemail"
)

// fakeSender is a libemail.Sender that records each message it is asked to
// send, or returns a configured error.
type fakeSender struct {
	sent chan libemail.Message
	err  error
}

func (f *fakeSender) Send(m libemail.Message) error {
	if f.err != nil {
		return f.err
	}
	f.sent <- m
	return nil
}

func testMessage(addr string) *libemail.TextEmail {
	return &libemail.TextEmail{
		From:    "no-reply@onlylogins.net",
		To:      []string{addr},
		Subject: "test",
		Body:    "hello",
	}
}

func TestQueue_Send(t *testing.T) {
	t.Parallel()

	mets := metrics.NewSet()
	sender := &fakeSender{sent: make(chan libemail.Message, capacity)}
	q := New(mets, sender)

	ctx, cancel := scope.WithCancel(scope.New())
	defer cancel()
	q.Start(ctx)

	m := testMessage("user@example.com")
	q.Submit(m)

	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool {
			return q.sent.Get() == 1
		}),
		wait.Timeout(2*time.Second),
		wait.Gap(10*time.Millisecond),
	))

	got := <-sender.sent
	must.Eq(t, got, libemail.Message(m))
	must.Zero(t, q.dropped.Get())
}

func TestQueue_FullDrops(t *testing.T) {
	t.Parallel()

	mets := metrics.NewSet()
	sender := &fakeSender{sent: make(chan libemail.Message, capacity)}
	q := New(mets, sender)

	// do not start the sender goroutine; fill the queue to capacity
	for i := 0; i < capacity; i++ {
		q.Submit(testMessage("user@example.com"))
	}

	must.Eq(t, len(q.queue), capacity)

	// one more must be dropped rather than queued
	q.Submit(testMessage("user@example.com"))

	must.Eq(t, len(q.queue), capacity)
	must.One(t, q.dropped.Get())
}

func TestQueue_SendErrorDrops(t *testing.T) {
	t.Parallel()

	mets := metrics.NewSet()
	sender := &fakeSender{err: errors.New("boom")}
	q := New(mets, sender)

	ctx, cancel := scope.WithCancel(scope.New())
	defer cancel()
	q.Start(ctx)

	q.Submit(testMessage("user@example.com"))

	must.Wait(t, wait.InitialSuccess(
		wait.BoolFunc(func() bool {
			return q.dropped.Get() == 1
		}),
		wait.Timeout(2*time.Second),
		wait.Gap(10*time.Millisecond),
	))

	must.Zero(t, q.sent.Get())
}
