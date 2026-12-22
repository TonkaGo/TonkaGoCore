# Users, roles and rights

Principle: **what is not allowed is forbidden.** Users get rights through
roles. A user with several roles may do everything that any of them allows.
Administrators may do everything.

## Two kinds of rights

### Workspaces: what a user may do with content

A role gets rights on a **path** and everything below it, separately for
documents, assets and objects. When a role has several matching paths, the
longest one counts.

| Right | Allows |
|---|---|
| List | see the element in the tree |
| View | open it |
| Create | create new elements below it |
| Save | change it, delete versions |
| Publish | put it online and take it offline |
| Rename | rename and move it (moving also needs **Create** on the target folder) |
| Delete | move it to the recycle bin |

### Global rights: which functions a user may use

| Key | Allows |
|---|---|
| `users.manage` | users and roles |
| `classes.manage` | classes, field collections |
| `languages.manage` | languages |
| `assets.upload` | upload files |
| `settings.manage` | system settings, routes, redirects, maintenance |
| `objects.admin_mode` | change [locked object fields](class-fields.md) |
| `theme.files` | edit templates, layout, theme CSS/JS and bricks |
| `events.view` | view the event log (only administrators see security events and the error log) |

Bundles add their own rights, for example `newsletters.manage`, `seo.manage` or
`ai.content`. The role editor shows them in a separate group.

A role can also define **which classes** a user may create (**Allowed object
classes**). Without an entry, all classes are allowed.

## Example: an editor for one section

A person should write news but not publish them:

| Workspace | Path | Rights |
|---|---|---|
| Documents | `/news` | List, View, Create, Save |
| Assets | `/news` | List, View, Create |
| Objects | `/news` | List, View, Create, Save |

Add the global right `assets.upload` and `News` as the allowed class.

For the approval, create a second role with **Publish** on the same paths. A
[workflow](documents.md#workflows) shows the state of the review.

## Create users

In the studio under **Users & rights**, or on the command line:

```bash
export TONKAGO_USER_PASSWORD='…'
tonkago user create anna anna@example.com "Anna Example"         # normal user
tonkago user create root root@example.com "Admin" --admin        # administrator
tonkago user reset-password anna
```

**Passwords** need at least 12 characters, a symbol and three character
classes. Common passwords, keyboard patterns and the user's own name are
rejected.

## Secure the sign-in

| Method | Setup |
|---|---|
| Passkey (fingerprint, security key) | each user in their profile; needs a real domain |
| Code by e-mail as second factor | each user in their profile |
| Company account (OpenID Connect) | `TONKAGO_OIDC_*`, see [deployment.md](deployment.md#authentication-oidc-passkeys-second-factor) |
| Turn off password login | `TONKAGO_PASSWORD_LOGIN_DISABLED=true` |

**Lost device?** An administrator resets the second factor in the user
administration: open the user, then **Reset 2FA**.

## Rights in your own code

Controllers of the website run with system rights. They check themselves what a
visitor may do. Bundle pages in the studio check with `host.Can` or with the
rights in the manifest, see [bundles.md](bundles.md).

## SMTP profiles

Configure [named transports](emails.md#named-transports), restart and open
the role editor. In SMTP, tick the profile names the role may send through.
For example, `smtp.send.main` permits the main transport. A website restriction
on that role also limits this grant. A separate role for another site does
not extend it. Administrators still respect the profile site list.

Keep the document publish permission and workspace. Newsletter campaigns
also require `newsletters.manage` on the site. Granting only the SMTP
permission is insufficient. The server verifies inherited and explicit
profiles even if the selector is hidden. Leave unneeded grants unchecked.
Legacy single-server configurations retain their existing permissions.

Trusted system flows such as password resets use the system account.
Public forms use their configured document and its site. Never take
transport names from public input. Review bundle code with system access.
