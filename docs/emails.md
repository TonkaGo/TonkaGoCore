# Email documents

Editors compose email documents in Studio. A controller or form sends a published document to individual recipients. Use [TonkaGoNewsletter](https://github.com/TonkaGo/TonkaGoNewsletter) for subscriber lists and campaigns.

## SMTP configuration

Choose one connection setup for the installation.

| What you need | Where to configure it |
|---|---|
| Different servers by website, separate newsletter accounts or role-based access | [Named transports](#named-transports) in `config/mailer.yaml` plus one environment variable per account |
| One shared server without profile selection | [Single server](#single-server) using `TONKAGO_SMTP_HOST` and related variables |

When the profile file is active, it supplies **all SMTP connections**.
`TONKAGO_SMTP_HOST` is optional and cannot act as a backup server.
`TONKAGO_SMTP_FROM` remains the fallback sender address in both modes.

### Named transports

In a Skeleton project, copy `config/mailer.example.yaml` to
`config/mailer.yaml`. Replace the example site keys with the keys of your
CMS websites. A domain alias or a language folder shares its website's
configuration.

`config/mailer.yaml`

```yaml
mailer:
  default: main
  transports:
    main:
      dsn_env: SMTP_MAIN_DSN
      sites: [shop]
    editorial:
      dsn_env: SMTP_EDITORIAL_DSN
      sites: [magazine]
    bulk:
      dsn_env: SMTP_BULK_DSN
      sites: [magazine]
```

Provide the corresponding values in the server environment. Skeleton
Compose reads the project's private `.env` file. Replace these fictional
credentials before starting the application. Keep real values out of Git.

```dotenv
SMTP_MAIN_DSN=smtp://store:REPLACE_ME@smtp.example.org:587
SMTP_EDITORIAL_DSN=smtp://editor:REPLACE_ME@smtp.example.net:587
SMTP_BULK_DSN=smtp://campaigns:REPLACE_ME@bulk.example.net:587
TONKAGO_SMTP_FROM=website@example.org
```

- `dsn_env` names a variable. Each value must include the `smtp://` scheme,
  username, password, host and explicit port. Percent-encode reserved characters
  in credentials, for example `%40` for `@`. Named connections require STARTTLS.
  Omit paths, query parameters and fragments. Implicit TLS via `smtps://` is unsupported.
- Omit `sites` to allow the profile on every website. An empty list is invalid.
  Use stable profile names. Existing campaigns refer to them.
- With multiple profiles, set `default` to an existing name. With one profile
  the default is automatic. System mail uses the installation default.
- Core reads `config/mailer.yaml` relative to its working directory at startup.
  Set `TONKAGO_MAILER_CONFIG` to use another file visible to the process.
  A missing explicitly selected file, missing DSN or invalid configuration
  prevents startup.

For Skeleton Compose, rebuild the application after changing the bundled
YAML file. Recreate the service to load the environment.

```bash
docker compose up -d --build --force-recreate tonkago
```

## Multisite sender addresses and SMTP servers

The **SMTP profile** selects the account used to deliver mail. The **From**
address comes from the email document, then the website, then
`TONKAGO_SMTP_FROM`. Make sure the selected account accepts that address.

### Example with two websites

1. In **Roles**, grant the required [SMTP permissions](permissions.md#smtp-profiles)
   for each website. For example, grant `smtp.send.editorial` to magazine editors
   and `smtp.send.bulk` to campaign operators. Newsletter operators also need
   `newsletters.manage` and the relevant document access.
2. In Studio website settings, leave `shop` on automatic selection. Only
   `main` allows that site. For `magazine` select `editorial` explicitly.
   The global default `main` is restricted to `shop` in this example.
3. In **Newsletter → Recipients**, select a published email document from
   `magazine`. An administrator can select `bulk` and save it as the
   newsletter default for that website. Choose **Use website setting** and
   save to clear this override.

| Message | Website key | SMTP profile | Server | Effective From |
|---|---|---|---|---|
| Order confirmation | `shop` | `main` | `smtp.example.org` | `orders@example.org` from website |
| Contact reply | `magazine` | `editorial` | `smtp.example.net` | `editor@example.net` from website |
| Newsletter | `magazine` | `bulk` | `bulk.example.net` | `digest@example.net` from email document |

### How Studio chooses the server

- With no explicit selection, a document uses the website's saved profile.
  If none is saved, Core uses the only profile allowed for that website,
  or the installation default when several are eligible.
- Studio hides the selector when the user has fewer than two choices.
  A role that allows just one account does not change the site's default.
  Missing permission for the resolved profile blocks sending.
- **Newsletter default** applies the website's newsletter preference, falling
  back to its normal site setting. **Use website setting** bypasses the
  newsletter preference. A direct profile choice overrides both.
- Campaigns retain the resolved profile name. Scheduled delivery and retries
  recheck access. A missing profile, revoked permission or connection failure
  never switches the message to a different account. Finish campaigns created
  without a profile before enabling named transports.
- A Studio document test uses the website profile. To verify the campaign
  route, check the [newsletter selection](https://tonkago.github.io/TonkaGoDocs/Newsletter/guide/#smtp-selection-and-permissions)
  separately.

### Single server

If `config/mailer.yaml` is absent and `TONKAGO_MAILER_CONFIG` is unset,
use the following environment variables for one shared relay.

```dotenv
TONKAGO_SMTP_HOST=smtp.example.org
TONKAGO_SMTP_PORT=587
TONKAGO_SMTP_USERNAME=website
TONKAGO_SMTP_PASSWORD=REPLACE_ME
TONKAGO_SMTP_FROM=website@example.org
TONKAGO_SMTP_REQUIRE_TLS=true
```

### Test delivery

`TONKAGO_MAIL_DEBUG_TO` redirects all messages, including copies, to one
address across the installation. It still uses the selected SMTP server.
For isolated [Mailpit tests](deployment.md#local-email-tests-with-mailpit),
use a test installation without an active profile file. The single-server
override cannot redirect named transports to Mailpit.

## Creating a template

`templates/site/emails/welcome.html`:

```html
<h1>{{ .Doc.Editable.Input "headline" }}</h1>
{{ .Doc.Editable.Wysiwyg "text" }}
<p>Your order number: {{ .Data.order }}</p>
```

Create a document of type **Email** in the studio, select the template and enter the subject, sender, recipient, CC, BCC and reply address under **Email settings**.

**Placeholders:** In the subject and in the texts, TonkaGo replaces `{{ name }}` with the value from `Data`. In the template, the same value is below `.Data.name`. Values are masked, unknown placeholders remain empty. This also applies to the input, textarea and WYSIWYG fields of a template under `site/emails/`, but not to bricks. A test send from the studio has no data: placeholders stay visible, `.Data` is empty and the e-mail log shows no parameters.

**Built-in Inky subset for ordinary HTML templates:** Tags such as `<container>`, `<row>` and `<button>` are translated into table-based HTML when sent, see [template-helpers.md](template-helpers.md#inky-email-markup-optional).

## Sending an email

From a form, without its own code: see [forms.md](forms.md#email-and-placeholders).

From a controller:

```go
_, err := c.Email.Send(c, site.EmailMessage{
	DocumentPath: "/emails/bestellung",
	Recipients:   []string{c.Field("email")},
	Data:         map[string]any{"name": c.Field("name"), "order": "A-1001"},
	Attachments: []site.EmailAttachment{
		{Filename: "agb.pdf", ContentType: "application/pdf", Data: pdf},
	},
})
```

| Field | Unspecified |
|---|---|
| `Recipients` | Recipient “To” of the document |
| `Cc`, `Bcc`, `ReplyTo` | Values of the document |
| Sender | Document, then Website, then `TONKAGO_SMTP_FROM` |

Attachments together are possible up to 20 MB. The document must be published.

**Unknown delivery status.** If the connection breaks off after the transfer, `Send` reports a `*site.DeliveryUnknown`. The mail can still have arrived.

In the studio: **More → Send test** Send to a test address, **Send email now** to the registered recipients.

## Email log

**Administration → Communication → Email Log** shows each mail with status, recipients, parameters and preview. Passwords, tokens and one-time links are replaced by `•••`, attachments listed only by name.

The latest 100,000 mails are kept. Number and age can be changed under **System settings → versions**. The log contains personal data, set a maximum age if necessary.

## Events

`mail.sent` and `mail.failed` are available on the [Event-Bus](events.md), for example for notifications.

## Troubleshooting

| Check | Where to look |
|---|---|
| Is the mail in the log, with what status? | E-mail log |
| Is a diversion active? | `TONKAGO_MAIL_DEBUG_TO` |
| Is the SMTP selector missing? | Check the active file, website keys and role grants. Studio needs two accessible options to display it. |
| Is the connection encrypted? | Named profiles always require STARTTLS. For a single server check `TONKAGO_SMTP_REQUIRE_TLS`. |
| Does it end up in spam? | SPF, DKIM and DMARC of the sender domain |

## Optional Foundation Inky v2 templates

The [Skeleton contact example](https://github.com/TonkaGo/skeleton/blob/master/docs/frontend.md#build-email-templates)
combines shared styles with `frontend/default/emails/contact.scss`. Its
Docker build reads short Inky sources from `templates/site/emails/*.inky.html`.
The compiled copies go to `/app/build/themes/site/emails/` in the image.
Local builds use `var/build/themes` as the private theme directory.
Studio still selects the same logical template path in both cases.
The contact email accepts `name`,
`email` and `message` as form data. Choose the template on an email
document and set the recipient there. Editing the document or submitting
a form does not run a compiler.

Use the official [Foundation Inky compiler](https://github.com/foundation/inky) at build time for its components, CSS inlining, responsive styles, layouts and includes. Compile only trusted sources and keep the runtime theme directory separate. The Skeleton and demo include a ready-to-use Dispatch example. To regenerate it with v2.0.0-beta.11, run:

```sh
sh inky/build.sh
```

For Dispatch the script runs Inky with `--hybrid --bulletproof-buttons` in the build step. Reload templates, choose **Foundation Inky - Dispatch** in an email document and save. Replace the example.org URL in the source before real delivery.

Core uses the same renderer for Studio editing, version previews and delivery. The suffix `.inky.html` under `site/emails/` identifies compiled HTML. It bypasses the legacy converter and preserves static Outlook conditional comments. Keep VML buttons static. Dynamic Go actions inside conditional comments cause a template load error. For dynamic buttons compile without `--bulletproof-buttons`. Use normal Go expressions and editable fields in the visible HTML. Runtime rich text is inserted after CSS inlining. Recipient data stays on the server and never goes to the compiler.

No compiler runs in Studio or during delivery. Projects using ordinary HTML or the built-in Inky subset need no setup. To opt out, choose an ordinary template.

### Complete Dispatch source

In the Skeleton, edit `templates/site/emails/dispatch.inky.html`. The demo uses `inky/dispatch.html`. The build uses the
`<!-- email-styles -->` marker to insert the compiled CSS before Inky
processes the template. Never edit the compiled output.

```html
<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{ .Subject }}</title>
<!-- email-styles -->
</head>
<body>
<div class="preheader">{{ .Subject }}</div>
<container>
  <div class="masthead">{{ .SiteName }}</div>
  <spacer height="24"></spacer>
  <row><column lg="12">
    <div class="copy"><p class="issue">FIELD NOTES</p>
    <h1>{{ .Doc.Editable.Input "headline" (dict "placeholder" "Headline") }}</h1>
    {{ .Doc.Editable.Wysiwyg "content" (dict "placeholder" "Your story") }}</div>
  </column></row>
  <row>
    <column lg="7" sm="12"><div class="copy"><h2>From the team</h2>{{ .Doc.Editable.Input "update" (dict "placeholder" "Team update") }}</div></column>
    <column lg="5" sm="12"><div class="note">{{ .Doc.Editable.Input "tip" (dict "placeholder" "Quick tip") }}</div></column>
  </row>
  <row><column lg="12">
    <button href="https://example.org/">Explore the project</button>
    {{ with .Data.UnsubscribeURL }}<a href="{{ . }}">Unsubscribe</a>{{ end }}
  </column></row>
</container>
</body></html>
```

Save these email-specific rules in `frontend/default/email.scss`.

```scss
body {
  background: #edf3f2;
}
.masthead {
  background: #093e41;
  color: white;
  padding: 24px;
  font-size: 20px;
  font-weight: bold;
}
.issue {
  color: #08675e;
  font-size: 12px;
  letter-spacing: 2px;
  font-weight: bold;
}
h1 {
  color: #103c40;
  font-size: 32px;
  line-height: 1.2;
}
.note {
  background: #e2f5ed;
  padding: 16px;
  color: #134b48;
}
.copy,
.note,
.footer {
  font-family: Arial, sans-serif;
  font-size: 16px;
  line-height: 1.55;
}
.copy {
  padding: 0 20px 16px;
}
.note {
  margin: 0 20px 16px;
}

.preheader {
  display: none !important;
  max-height: 0;
  overflow: hidden;
  mso-hide: all;
}
```

With Bun or Node and npm installed, the project script runs Vite and reads
the `default/email.scss` entry from `frontend/dist/.vite/manifest.json`.
Inky receives the resulting stylesheet at build time. The email uses inline
declarations and media queries, so recipients never need the CMS asset
server for CSS. Hybrid rows use zero-size type for column spacing. Keep a
font size on dynamic text wrappers. Studio reserves 80px for empty inline
rich text fields while editing.

For a local Skeleton installation run `sh inky/build.sh` after template
or email SCSS changes. Set `TONKAGO_THEMES_DIR=./var/build/themes` for
the server. Commit only the sources. Docker rebuilds the private templates
automatically when the image is built. The separate demo still tracks
its generated email files. Create an Email document, choose Dispatch and set the subject.
Fill in the headline, story, update and tip, publish and send a preview
to a test mailbox. Check the two columns on desktop and their stacked
layout on a phone. The unsubscribe link appears only when the sender
supplies `UnsubscribeURL`. Keep it for newsletter campaigns.
