# OnlyLogins

[![License: AGPL v3](https://img.shields.io/badge/License-AGPL%20v3-a56612.svg?style=flat-square&labelColor=1f1a13)](LICENSE)
[![GitHub Release](https://img.shields.io/github/v/release/cattlecloud/onlylogins?style=flat-square&labelColor=1f1a13&color=a56612&label=GitHub%20Release)](https://github.com/cattlecloud/onlylogins/releases)
[![Run CI Tests](https://img.shields.io/github/actions/workflow/status/cattlecloud/onlylogins/ci.yaml?style=flat-square&labelColor=1f1a13&label=Run%20CI%20Tests&logo=github&color=a56612)](https://github.com/cattlecloud/onlylogins/actions/workflows/ci.yaml)

<img align="right" height="400" src="https://cattlecloudcdn.nyc3.cdn.digitaloceanspaces.com/onlylogins/basics/onlylogins3.jpeg">

OnlyLogins is an open source password manager that makes managing your secret
information like passwords, website login credentials, API tokens, and backup
codes simple and secure. Your data is encrypted using your own secret
passphrase and cannot be decrypted without it. Two-factor authentication with an
authenticator app is optional, and no USB dongle or email account is required to
access your data.

Check out [onlylogins.net](https://onlylogins.net) to store your passwords for free.

### Features

- Manage passwords, website login credentials, API tokens, and backup codes.
- Encrypt everything with your own secret passphrase. Nothing gets decrypted without it.
- Optionally protect your account with two-factor authentication from any TOTP authenticator app.
- No USB dongles or email accounts required. Your data is yours.
- Store your passwords for free [online](https://onlylogins.net), or self-host your own instance.

### Contributing

We welcome contributions from the OnlyLogins user base. Before you start coding,
please open an issue with the following information:

- Details on the feature you'd like to see and the problem you hope to solve,
  including how you envision using the feature.
- Your wish to contribute the code, your proposed solution, and the test plan.

Creating the issue opens a discussion with us so that we can collect feedback,
help with design, track the feature request, and better review your code PR.
This initial discussion and collaboration ensures that you have the support
you need to implement and test your enhancement.

If you'd like to contribute to an existing issue, you should post in the issue
before starting. Let us know you'd like to work on it and your proposed solution.

#### AI Policy

Please do not submit pure AI-generated pull requests. Using agents for
assistance in code exploration and development is permissible, but do
be courteous and avoid submitting code that you yourself haven't reviewed.
If you can't be bothered to think critically about your changes, why
should we?

### Security

If you find a security vulnerability please exercise responsible disclosure
by privately emailing a repository maintainer before going public with your
findings. This includes issues with the source code or in the hosting of our
SaaS product website.

- seth@cattlecloud.net

### Bug Reports

Find a bug? Report it! Use the [issues](https://github.com/cattlecloud/onlylogins/issues)
page to report functional problems.

### Development

#### Running Locally

Assuming you have a working Go toolchain, getting started is as easy as running
a few [Justfile](https://just.systems/man/en/) targets.

```shell
# Install local tooling, run linters and tests
just init lint tests
```

```shell
# Run the instance, which listens on localhost:3000
just run ./hack/dev.toml
```

#### Running Without a TPM

When running locally a TPM is not required. Set `vault.passphrase` to a
plaintext passphrase (in the quasi-uuid4 format) instead of sealing it to a
TPM:

```toml
[vault]
passphrase = "f47ac10b-58cc-4372-a567-0e02b2c3d479"
```

See [TPM Operations](#tpm-operations) for the production path.

#### Accessing the Database

```shell
# Open the SQLite file
just db-open ./hack/dev.toml

# Completely delete the SQLite file
just db-reset ./hack/dev.toml
```

#### Using Memcached

A [memcached](https://www.memcached.org) instance should be made available for
storing session state. For local development a Justfile target exists as a
convenience, and works with the `hack/dev.toml` configuration. If the `memcached`
configuration is not set, session state is stored only in-process and expire
after five minutes.

```shell
# Start a local memcached listening on /tmp/mc.sock
just mc-run

# Show stats output of the local memcached
just mc-stats
```

#### Metrics

Running the agent exposes a Prometheus-style metrics endpoint at `/api/metrics`.
You can it with [Prometheus](https://prometheus.io) and present it with
[Grafana](https://grafana.com/), or any other compatible tooling.


```shell
curl http://localhost:3000/api/metrics
```

Application metrics use the `ol_` prefix. Go application metrics start with the
`go_` prefix and process metrics the `process_` prefix.

The endpoint is unauthenticated, so if your instance is reachable from the
internet you should restrict access.

#### Stripe Integration

Note: it is not necessary to integrate with Stripe for local development or for
running your own instance. If the stripe configuration is left unset, `onlylogins`
will automatically exclude the subscription features.

1. download the [Stripe CLI](https://docs.stripe.com/stripe-cli/install?install-method=linux) tool

2. login using the tool

```shell
stripe login
```

3. run the tool to proxy

```shell
stripe listen --all-snapshot --forward-to localhost:3000/api/stripe/webhooks
```

4. be sure to use the "Test" environment for development and "Sandbox" for QA

#### Releasing

Create a new artifact for the next patch version.

```shell
just patch
```

Or supply a specific version tag.

```shell
just artifact <tag>
```

Use the `deploy.sh` script to SCP and restart the service.

```shell
just deploy <host>
```

### Architecture

When working on OnlyLogins, there are a few key packages that you should be
familiar with before making changes. Understanding these will help you get
started.

- `agent/` - The main entrypoint of the long-lived web service
  - `agent/cronjobs/` - Creates background tasks that run periodically
  - `agent/web/` - Creates the HTTP, HTMX, and API web handlers
- `database/` - Storage layer backed by SQLite
- `hack/` - Contains example configuration and mock packages
- `pkg/` - Contains numerous helper packages
  - `pkg/encrypt/` - Where the security happens
  - `pkg/sitecontent/` - Models that bridge storage and web layers
- `ui/` - Defines HTML templates and CSS, Javascript files

#### Technologies

The OnlyLogins project makes use of specific "boring" technologies that
help make the code simple to reason about, which is important for the
security guarantees necessary in something like a password manager. The
bar for introducing additional complex technologies is extremely high.

We like to think of this as the "GoSH" stack.

- Go Programming Language (https://go.dev)
- SQLite database (https://sqlite.org/index.html)
- Memcached (https://www.memcached.org)
- HTMX (https://htmx.org)

### TPM Operations

In staging and production the global cypher passphrase is unsealed from a
Trusted Platform Module (TPM) at startup, binding the secret to the hardware of
a specific machine. The `tpm` subcommands walk through preparing a sealed blob,
in the order they are used to bring up a production agent.

Note: the `tpm` subcommands access the TPM device directly, so run them as
root (or as a user that belongs to the `tpm` group) to list devices, seal, and
verify.

#### 1. Discover devices

List the TPM 2.0 devices available on the system to identify the device path.

```shell
onlylogins tpm devices
```

#### 2. Seal the passphrase

Seal a passphrase to the TPM, read from standard input. The passphrase must be
in the quasi-uuid4 format expected by the cypher (36 hexadecimal digits and
hyphens). By default the blob is sealed to PCRs 0, 1, and 2; override with
`--pcrs`.

```shell
onlylogins tpm seal --device /dev/tpmrm0 --output /etc/onlylogins/sealed <<< $(uuid-tool)
```

Store a paper copy of the passphrase in a secure location.

#### 3. Verify the sealed blob

Confirm the blob unseals on this machine and that the decrypted passphrase
matches the expected format.

```shell
onlylogins tpm verify --device /dev/tpmrm0 --input /etc/onlylogins/sealed
```

#### 4. Configure the cypher

Point the agent at the sealed blob and the TPM device. Ensure the agent runs
as a user with sufficient permission to read the sealed file, and access the
tpm device.

```toml
[vault]
sealed = "/etc/onlylogins/sealed"
device = "/dev/tpmrm0"
```

### Self-Hosting

New versions of OnlyLogins are made available on the [releases](https://github.com/cattlecloud/onlylogins/releases)
page. Both an executable binary and a APT package (`.deb`) are distributed for
Linux on AMD64; the `.deb` targets Ubuntu 26.04 LTS. See the development
section above for instructions on compiling custom versions. Use the
[hack/dev.toml](https://github.com/cattlecloud/onlylogins/blob/main/hack/dev.toml)
as a reference for setting up configuration. Before you host on an
ARM64 instance, note that the [argon2](https://cs.opensource.google/go/x/crypto/+/refs/tags/v0.59.0:argon2/)
crypto package is optimized only for AMD64.

#### Installing from APT Package

The APT package simplifies self-hosted installations on Ubuntu servers. Note
that it specifically targets Ubuntu 26.04; other systems may have different
dependency requirements.

```shell
apt install ./onlylogins_X.Y.Z_amd64.deb
```

The installation process will prompt for a global vault passphrase, which must
be in UUIDv4 format. The key is sealed to the server's TPM and produces the
encryption file at `/etc/onlylogins/sealed`. Keep a paper copy of this passphrase
so that you can do a TPM re-seal procedure to recreate that encrypted file
in the event of BIOS or firmware upgrades. If the server does not have a TPM,
the package installs, but the agent will not start until you configure the
passphrase manually. See [TPM Operations](#tpm-operations).

Upgrades never change the sealed passphrase. To re-seal it (for example after a
firmware update), remove `/etc/onlylogins/sealed` and run
`dpkg-reconfigure onlylogins`, entering the original passphrase.

The package installs the `onlylogins` binary at `/usr/bin/onlylogins`, creates
a dedicated `onlylogins` service user and adds it to the `tss` group, depends
on the `memcached` package that ships with Ubuntu (connected over
`127.0.0.1:11211`), and installs a `onlylogins.service` systemd unit.

Before starting the service, edit `/etc/onlylogins/config.toml` and set the
`[runtime].domain` and `[http].advertise` values to your public domain. Adjust
any other configuration as needed.

Enable and start the service.

```shell
systemctl enable --now onlylogins
systemctl start onlylogins
```

`apt remove onlylogins` keeps the database and sealed passphrase so a reinstall
can resume. `apt purge onlylogins` is destructive and deletes the sealed
passphrase, the database and snapshots under `/var/lib/onlylogins`, and the
`onlylogins` user and group.

#### Setup a Reverse Proxy

You will need to install and configure a reverse proxy of your choice, ideally
one that automatically manages TLS certificates, such as
[Caddy](https://caddyserver.com).

The agent rate-limits login attempts by client IP, taking the address from the
`Forwarded`, `X-Forwarded-For`, or `X-Real-IP` header set by the proxy.
Configure the proxy to replace those headers with the actual connecting client
rather than passing through values supplied by the client. Caddy does this by
default. With Nginx, use `proxy_set_header X-Forwarded-For $remote_addr;`.


#### Verifying a Release

Release binaries are signed with a SLSA build provenance attestation, generated
by the `actions/attest` GitHub Action and stored against this repository. The
attestation records the exact commit and workflow that produced the binary, so
you can confirm the file you downloaded is the one built by our release pipeline.

Use the [GitHub CLI](https://cli.github.com) to verify a downloaded binary:

```shell
gh attestation verify --repo cattlecloud/onlylogins ./onlylogins
```

`gh` checks the file's SHA256 digest against the attestation stored for the
repository, so the filename does not need to match the release asset. The
command succeeds when the binary matches an attestation produced from this
repository.

The APT package is attested the same way; pass its path to the same
command:

```shell
gh attestation verify --repo cattlecloud/onlylogins ./onlylogins_X.Y.Z_amd64.deb
```

#### Running

Launch the agent specifying the `agent` subcommand with the path
to your configuration file.

```shell
onlylogins agent -c ./hack/dev.toml
```

When running the agent under systemd, set `MemorySwapMax=0` in the service unit
so the process memory is never swapped out. This prevents any in-memory secrets
from being written to disk. The unit installed by the APT package already sets
this.

#### HTTP or Unix Socket

The agent serves plain HTTP over TCP on a configured address + port. This is
suitable for local development or if combined with a service mesh proxy sharing
a linux network namespace.

```toml
[http]
address   = "localhost"
port      = 3000
advertise = "http://localhost:3000"
```

As an alternative, the agent can listen on a unix socket. The socket file is
created with mode `0660`, so access is restricted to the agent's user and group
on the host. This is useful when the agent runs inside a network namespace
(where a TCP listener is not reachable) apart from the proxy, or on hosts without
namespace support such as FreeBSD and OpenBSD. Use a reverse proxy with unix
socket support (e.g. Caddy or Nginx) for HTTPS ingress.


```toml
[http]
socket    = "/run/onlylogins/http.sock"
advertise = "https://onlylogins.example.com"
```

`socket` and `address`/`port` are mutually exclusive; configuring both is an
error. `advertise` is always required and must be the public URL clients use to
reach the instance, since it is used to generate absolute links.

#### SMTP Email

Configuring an SMTP server for outbound email is optional. If the `[smtp]`
block is omitted, OnlyLogins disables email and sends nothing.

```toml
[smtp]
outbound  = "mail.example.com"
port      = 587
username  = ""
password  = ""
from      = "no-reply@onlylogins.example.com"
reply-to  = "support@onlylogins.example.com"
```

- `outbound` and `port` identify the SMTP server; it must support STARTTLS
  (direct SSL is unsupported).
- `username` and `password` are optional, but must be set together
  (all or nothing) when the server requires authentication.
- `from` is the address used in the "From" field; `reply-to` optionally sets
  the "Reply-To" field.

### TPM group

Note: run the agent as a dedicated service user that belongs to the `tss` group.
`tss` stands for "tpm software stack". On a typical Linux host the TPM device
nodes (`/dev/tpm0` and `/dev/tpmrm0`) are owned by the `tss` group, which the
agent needs to unseal the cypher passphrase.

When installing from the APT package this is handled automatically. The
package depends on `tpm-udev` (which provides the `tss` group) and adds the
`onlylogins` service user to it. For manual installs:

```shell
# create an onlylogins service user
useradd --system --no-create-home --shell /usr/sbin/nologin onlylogins

# make onlylogins belong to tss group
usermod --append --groups tss onlylogins
```

### License

OnlyLogins is made available under the [AGPL-3.0](LICENSE) license.

The AGPL-3.0 is a strong copyleft license that imposes obligations materially
broader than those of permissive licenses. Any use, reproduction, modification,
or distribution of the OnlyLogins source code - including making a modified
version available to third parties over a network - is subject to the terms and
conditions of that license, and such terms should be reviewed in full prior to
any such activity.

CattleCloud LLC, as the copyright holder and owner of this repository, reserves
all rights not expressly granted under the AGPL-3.0. No additional permission
or exception is granted, whether by implication, estoppel, or otherwise, and
CattleCloud LLC intends to enforce the terms of the license to the fullest
extent permitted by applicable law.
