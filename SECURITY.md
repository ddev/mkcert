# Security policy

## Scope

The DDEV fork of mkcert is for HTTPS on local development machines. When you
request installation, mkcert adds a local certificate authority (CA) to
supported system and browser trust stores. Those stores can then trust
certificates issued by the CA. That trust extends to certificates for hostnames
outside your local projects. Production and end-user deployments are outside
mkcert's intended use.

Keep the CA private key (`rootCA-key.pem`) private. Anyone with a copy can issue
certificates that machines trusting your CA will accept. To add trust on another
development device, use only the public CA certificate (`rootCA.pem`).

If you control a domain and its DNS and prefer to use the trust roots already
on your machine, DDEV supports [Let's Encrypt certificates for local projects][acme].

## What to report

Please report security problems in the DDEV fork that affect its intended use.
Examples include mkcert exposing the CA private key, installing a CA without a
request to install it, or changing trust entries for an unrelated CA. The
requested installation of a local CA and the trust it grants are expected.

For reports specific to the original FiloSottile release, follow its
[upstream security policy][upstream]. If you're unsure whether the DDEV fork is
affected, report it privately and describe the potential impact.

## Reporting a vulnerability

Use **Report a vulnerability** on the [mkcert security page][report]. Keep
potential vulnerabilities out of public issues, discussions, and chat.

Include the mkcert version and where you obtained it, the operating system,
and the affected browser or trust store. Describe what you asked mkcert to do,
what happened, and the security impact. Redact private keys, credentials, and
private project data.

[acme]: https://docs.ddev.com/en/latest/users/extend/custom-tls-certificates/#lets-encrypt-certificates-for-local-projects-with-your-own-domain
[upstream]: https://filippo.io/maintenance#security
[report]: https://github.com/ddev/mkcert/security/policy
