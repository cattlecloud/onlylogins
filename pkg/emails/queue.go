// Copyright (c) 2026 Cattle Cloud LLC
// SPDX-License-Identifier: AGPL-3.0

package emails

import (
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"github.com/VictoriaMetrics/metrics"
	"oss.indeed.com/go/libemail"
)

const (
	// maximum number of messages to hold while sending; otherwise we just
	// start dropping messages
	capacity = 128
)

func New(mets *metrics.Set, sender libemail.Sender) *Queue {
	return &Queue{
		log:     ulog.New("emails"),
		sender:  sender,
		queue:   make(chan libemail.Message, capacity),
		sent:    mets.NewCounter("ol_emails_sent_total"),
		dropped: mets.NewCounter("ol_emails_dropped_total"),
	}
}

type Queue struct {
	log    *ulog.Log
	sender libemail.Sender

	queue   chan libemail.Message
	sent    *metrics.Counter
	dropped *metrics.Counter
}

// Submit places a message on the queue to be sent in the background. If the
// queue is full the message is dropped.
func (q *Queue) Submit(m libemail.Message) {
	select {
	case q.queue <- m:
		// queued for sending
	default:
		q.dropped.Inc()
		q.log.W.Fmt("email queue is full; dropping message to %v", m.Recipients())
	}
}

// Start launches the background goroutine that drains the queue and sends
// messages one at a time.
func (q *Queue) Start(ctx scope.C) {
	// run the processor in the background until ctx is done
	go q.run(ctx)
}

func (q *Queue) run(ctx scope.C) {
	for {
		select {
		case <-ctx.Done():
			q.log.I.Fmt("email queue shutting down")
			return
		case m := <-q.queue:
			q.send(m)
		}
	}
}

func (q *Queue) send(m libemail.Message) {
	if err := q.sender.Send(m); err != nil {
		q.dropped.Inc()
		q.log.W.Fmt("unable to send email to %v: %v", m.Recipients(), err)
		return
	}

	q.sent.Inc()
}
