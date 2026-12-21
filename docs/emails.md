# Email documents

Editors compose email documents in Studio. A controller or form sends a published document to individual recipients. Use [TonkaGoNewsletter](https://github.com/TonkaGo/TonkaGoNewsletter) for subscriber lists and campaigns.

## SMTP configuration

```bash
TONKAGO_SMTP_HOST=smtp.example.com
TONKAGO_SMTP_PORT=587
TONKAGO_SMTP_USERNAME=…
TONKAGO_SMTP_PASSWORD=…
TONKAGO_SMTP_FROM=website@example.com
```

For testing:

- `TONKAGO_MAIL_DEBUG_TO=ich@example.com` redirects **all** mails to this address, including copies.
- [Mailpit](deployment.md#local-email-tests-with-mailpit) intercepts mail locally.

## Creating a template

`templates/site/emails/welcome.html`:

```html
<h1>{{ .Doc.Editable.Input "headline" }}</h1>
{{ .Doc.Editable.Wysiwyg "text" }}
<p>Your order number: {{ .Data.order }}</p>
```

Create a document of type **Email** in the studio, select the template and enter the subject, sender, recipient, CC, BCC and reply address under **Email settings**.

**Placeholders:** In the subject and in the texts, TonkaGo replaces `{{ name }}` with the value from `Data`. In the template, the same value is below `.Data.name`. Values are masked, unknown placeholders remain empty.

**Inky:** Tags such as `<container>`, `<row>` and `<button>` are translated into table-based HTML when sent, see [template-helpers.md](template-helpers.md#inky-email-markup-optional).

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

| Testing | Where: |
|---|---|
| Is the mail in the log, with what status? | E-mail log |
| Is a diversion active? | `TONKAGO_MAIL_DEBUG_TO` |
| Does the server reject unencrypted connections? | `TONKAGO_SMTP_REQUIRE_TLS` |
| Does it end up in spam? | SPF, DKIM and DMARC of the sender domain |

## Optional Foundation Inky v2 templates

Use the official [Foundation Inky compiler](https://github.com/foundation/inky) at build time for its components, CSS inlining, responsive styles, layouts and includes. Keep trusted source files outside the theme. The Skeleton and demo include a ready-to-use Dispatch example. To regenerate it with v2.0.0-beta.11, run:

```sh
./inky/build.sh
```

The script runs Inky with `--hybrid --bulletproof-buttons` and writes `templates/site/emails/dispatch.inky.html`. Reload templates, choose **Foundation Inky - Dispatch** in an email document and save. Replace the example.org URL in the source before real delivery.

Core uses the same renderer for Studio editing, version previews and delivery. The suffix `.inky.html` under `site/emails/` identifies compiled HTML. It bypasses the legacy converter and preserves static Outlook conditional comments. Keep VML buttons static. Dynamic Go actions inside conditional comments cause a template load error. For dynamic buttons compile without `--bulletproof-buttons`. Use normal Go expressions and editable fields in the visible HTML. Runtime rich text is inserted after CSS inlining. Recipient data stays on the server and never goes to the compiler.

No compiler runs in Studio or during delivery. Projects using ordinary HTML or the built-in Inky subset need no setup. To opt out, choose an ordinary template.
