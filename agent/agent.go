// Copyright (c) 2026 CattleCloud LLC
// SPDX-License-Identifier: AGPL-3.0

package agent

import (
	"fmt"
	"net/smtp"
	"time"

	"cattlecloud.net/go/memc"
	"cattlecloud.net/go/scope"
	"cattlecloud.net/go/ulog"
	"cattlecloud.net/go/webtools/httpclient"
	"cattlecloud.net/go/webtools/middles/oauth"
	"cattlecloud.net/go/webtools/middles/oauth/nonces"
	"cattlecloud.net/go/webtools/ratelimit"
	"cattlecloud.net/go/webtools/runtime"
	"cattlecloud.net/onlylogins/agent/cronjobs"
	"cattlecloud.net/onlylogins/agent/web"
	"cattlecloud.net/onlylogins/database"
	"cattlecloud.net/onlylogins/pkg/crons"
	"cattlecloud.net/onlylogins/pkg/crons/dispatch"
	"cattlecloud.net/onlylogins/pkg/emails"
	"cattlecloud.net/onlylogins/pkg/emails/messages"
	"cattlecloud.net/onlylogins/pkg/encrypt"
	"cattlecloud.net/onlylogins/pkg/memcache"
	"cattlecloud.net/onlylogins/pkg/payments"
	"cattlecloud.net/onlylogins/pkg/sessions"
	"cattlecloud.net/onlylogins/pkg/users"
	"github.com/VictoriaMetrics/metrics"
	"github.com/shoenig/ignore"
	"github.com/shoenig/lang"
	"oss.indeed.com/go/libemail"
)

// loginRateLimit and loginRateWindow configure the fixed-window rate limit
// applied to the login endpoint.
const (
	loginRateLimit  = 33
	loginRateWindow = time.Hour
)

type OnlyLogins struct {
	log    *ulog.Log
	config *Config
}

func New(config *Config) *OnlyLogins {
	return &OnlyLogins{
		log:    ulog.New("agent"),
		config: config,
	}
}

func (l *OnlyLogins) Start(parent scope.C) error {
	l.log.I.Fmt("starting up each component ...")
	db, dberr := l.connectDB(parent)
	if dberr != nil {
		return dberr
	}
	defer ignore.Close(db)

	// metrics accumulation
	mets := metrics.NewSet()

	// create memcached client
	mcache := l.cache(mets)

	// create oauth token mint
	mint := nonces.New()

	// create an http client we can use everywhere
	httpc := httpclient.Get()

	// create the environment configuration
	env := runtime.Setup(l.config.Runtime)

	// create a cookies factory
	cookies := &oauth.CookieFactory[users.Identity]{
		Name:   "onlylogins-session",
		Secure: env.NonLocal(),
		Clock:  time.Now,
	}

	// create sessions cache with volatile + memcached backends
	scache := sessions.NewCache(
		cookies,
		sessions.New(mcache),
	)

	// administration council
	council := users.NewCouncil(l.config.Users.Administrators, db.Admin())
	council.Sync(parent) // setup administrators

	// cypher used to encrypt share links
	cypher := encrypt.NewFromConfig(l.config.Cypher)

	// stripe payments client
	stripec := lang.Maybe(l.config.Stripe.Empty(), payments.Null(), payments.New(l.config.Stripe))

	// email smtp outbound server
	equeue, composer := l.emails(mets)
	equeue.Start(parent)

	// create rate limit mechanism
	limits := ratelimit.New(ratelimit.WithLimit(loginRateLimit), ratelimit.WithWindow(loginRateWindow))

	// startup http web application
	webapp := web.New(l.config.HTTP, &web.Objects{
		Environment: env,
		Council:     council,
		Store:       db,
		Scache:      scache,
		HTTPC:       httpc,
		Metrics:     mets,
		Mcache:      mcache,
		Mint:        mint,
		Cypher:      cypher,
		Payments:    stripec,
		Emails:      equeue,
		Composer:    composer,
		Limiter:     limits,
	})
	go webapp.Start(parent)

	// startup cron framework and registrations
	l.crons(parent, db, stripec)

	// wait for overall context to complete
	<-parent.Done()
	l.log.I.Fmt("exit; goodbye!")
	return nil
}

func (l *OnlyLogins) connectDB(parent scope.C) (database.Store, error) {
	// open database file
	db, oerr := database.Open(l.config.Database)
	if oerr != nil {
		return nil, oerr
	}

	// enable short timeout
	ctx, cancel := scope.WithTTL(parent, 3*time.Second)
	defer cancel()

	// execute initialization sql statements
	if err := db.Init(ctx); err != nil {
		return nil, err
	}

	return db, nil
}

func (l *OnlyLogins) cache(mets *metrics.Set) memcache.Client {
	if l.config.Cache.Empty() {
		l.log.W.Fmt("memcached is disabled; sessions are volatile")
		return memcache.Null()
	}

	// create underlying memcache
	mc := memc.New(
		l.config.Cache.Instances,
		memc.SetDialTimeout(l.config.Cache.DialTimeout),
		memc.SetDefaultTTL(l.config.Cache.DefaultTTL),
		memc.SetIdleConnections(l.config.Cache.IdleConnections),
	)

	// use our shim with metrics, etc.
	return memcache.New(mc, mets)
}

func (l *OnlyLogins) emails(mets *metrics.Set) (*emails.Queue, *messages.Composer) {
	if l.config.SMTP.Empty() {
		l.log.W.Fmt("smtp is disabled; no emails will be sent")
		return emails.New(mets, emails.Null()), new(messages.Composer)
	}

	sender := libemail.NewSMTPSender(libemail.SMTPSenderOptions{
		Address:      fmt.Sprintf("%s:%d", l.config.SMTP.Outbound, l.config.SMTP.Port),
		SendMailFunc: smtp.SendMail,
		Auth: smtp.PlainAuth(
			"", // identity left unset
			l.config.SMTP.Username,
			l.config.SMTP.Password,
			l.config.SMTP.Outbound,
		),
	})

	composer := &messages.Composer{
		From:    l.config.SMTP.From,
		ReplyTo: l.config.SMTP.ReplyTo,
		BaseURL: l.config.HTTP.Advertise,
	}

	return emails.New(mets, sender), composer
}

func (l *OnlyLogins) crons(parent scope.C, store database.Store, client payments.Client) {
	dc := dispatch.New(parent, store.Crons())

	register := func(job crons.Cronjob) {
		if err := dc.Register(job); err != nil {
			l.log.E.Fmt("unable to register cronjob %s: %v", job.Name(), err)
		}
	}

	register(cronjobs.NewSnapshots(
		l.config.Crons.Snapshots,
		l.config.Database,
		store,
	))

	register(cronjobs.NewDailyDBM(
		l.config.Crons.DailyDBM,
		store,
	))

	register(cronjobs.NewWeeklyDBM(
		l.config.Crons.WeeklyDBM,
		store,
	))

	register(cronjobs.NewMonthlyDBM(
		l.config.Crons.MonthlyDBM,
		store,
	))

	register(cronjobs.NewSyncSubscriptions(
		l.config.Crons.SubscriptionSync,
		store,
	))

	register(cronjobs.NewRetryStripeEvents(
		l.config.Crons.StripeEvents,
		store,
		client,
	))
}
