# Event bus

The event bus distributes committed changes to search indexing, AI automations, bundles and project subscribers.

## How it works

1. Lifecycle hooks (`WithHook` and `HookProvider`) run synchronously before a change. Returning an error vetoes the operation.
2. The host records subsequent events in the `event_log` outbox (migration `0078`).
3. A delivery worker passes the events to each subscription in id order. `event_cursors` remembers the position per subscriber.
   - Delivery survives restarts. Guarantee: at least once.
   - If a trader runs with error, the same event is delivered again later (backoff 2 s, 4 s, 8 s ...).
   - With several instances, only one delivers thanks to Advisory-Lock.
   - Delivery comes about 2 seconds after the letter, so an event whose transaction is still open is not skipped.
4. A **new subscription** starts after the latest event. It doesn't play the history.
5. The log will be cleaned after 30 days.

## Events

| Name of name | When | Data (`data`) |
|---|---|---|
| `document.create`, `document.save`, `document.publish`, `document.unpublish`, `document.delete`, `document.move`, `document.rename` | Document lifecycle | `save`: `changes` (modified editables); `move`/`rename`: `old_path` |
| `object.*` (same actions) | Objects | `save`: `changes` (modified fields); `move`/`rename`: `old_path` |
| `asset.*` (same actions) | Assets | `move`/`rename`: `old_path` |
| `document.convert`, `document.lock` | Type change, edit lock | As in the studio event |
| `form.submitted` | Form sent | `form`, `object_id`, `path` (no cell values) |
| `newsletter.confirmed`, `newsletter.unsubscribed` | Double opt-in confirmed, unsubscribed (newsletter bundle) | – |
| `newsletter.campaign.scheduled`, `.started`, `.paused`, `.resumed`, `.completed`, `.cancelled`, `.failed` | Campaign planned, started, paused, continued, completed, cancelled; `failed` = stopped by the shipment itself (newsletter bundle) | `campaign_id`, `site_id`, `document_id`, `status`, `subject`, `recipients`, `sent`, `failed` (numbers), `reason` (at break), `scheduled_at` |
| `mail.sent`, `mail.failed` | Sent mail, failed | `document_id`, `subject`, `recipients` (number), `status`, `system` |
| `page.not_found` | Page answered with 404 | `path`, `host` |
| `search.no_results` | Search without hits (first page) | `query` (max. 100 characters) |
| `job.failed` | Cron job or background job failed | `job`, `bundle` or `job_id`, `error` |
| `security.login`, `security.login_failed`, `security.password_change_failed` | Registration | `username`, `ip`, `locked` |
| `custom.*` | own events from controllers | Free (JSON, max. 16 KB) |
| `<bundle>.*` | Own Events from Bundles | Free |

Each event also has `kind`, `element_id`, `path`, `user_id`, `source` (`core`, `public`, `controller`, `bundle`), `origin`, `depth` and `time`.

### Following a change in Studio

Open **Administration → Logs → Event Log** and filter by an event
name such as `document.save`. For a change made through the bundle host,
look for `bundle` in the source column. The data column identifies the
registered bundle key and host operation. The existing user ID identifies
the actor, including an automation owner. A system operation has no user
ID. The change list contains field names, without their values.

For a document with a known path, the Core records `site_key` and
`site_id` when a configured root matches. The most specific root wins.
Shared assets and objects have their own workspace paths. The Core does
not infer a website for them.

Scheduled work that passes the scheduler context to the host also carries
the job name. The original event origin and depth remain available for
automations. Use the Cron jobs view for start times, duration, skipped runs
and results. Regular successful runs do not add a second event for each
scheduler tick. A manual start records acceptance, not completion.

### Security events

Only administrators can read `security.*` in Studio. Subscribers must
explicitly opt in with `Security: true`.

| Filter | What it records |
|---|---|
| `security.bundle_denied` | Rejected plugin manifest access or a permission denial from an instrumented host write. Repeated denials are rate limited by user and bundle. |
| `security.bundle_theme` | Successful template changes, the site key (empty for shared files), the file count and up to 20 paths. No template content is included. |
| `security.bundle_draft` | A private draft saved through the bundle host, including its document ID. |
| `security.job_started` | The user who requested a manual scheduler run, the registered job and its bundle. |
| `security.user_create`, `security.user_update` | Account changes by an administrator. Includes `target_user_id`, `username`, the admin or active flag and, for updates, the names of changed fields. |
| `security.user_password_reset`, `security.user_twofa_reset` | Reset of another account's password or second factors. Includes `target_user_id`. |
| `security.role_create`, `security.role_update`, `security.role_delete` | Role changes. Includes the role ID and name, `permissions_added`, `permissions_removed` and the number of workspace grants. A deletion records how many users had the role. |
| `security.role_assign`, `security.role_unassign` | A role given to or taken from `target_user_id`. |
| `security.maintenance` | A website [locked for visitors](maintenance.md) or opened again. Includes `site_id` (0 for all websites) and `enabled`. |
| `security.share_create`, `security.share_delete` | A [time-limited link](documents.md#time-limited-links) created or ended. Includes the link ID, the element, the end date and whether it has a password. The address is not included. |
| `security.password_change`, `security.email_change`, `security.twofa_email`, `security.passkey_add`, `security.passkey_delete` | Changes users make to their own sign-in. |

Account events never contain passwords, codes, credential IDs or e-mail
addresses. `user_id` is always the acting user.

These entries cover host operations. They cannot track direct SQL in
third-party code or decisions made entirely within a bundle. The event log
uses the existing retention policy and best-effort inserts. It is not an
immutable audit archive.

### Preventing abuse and event loops

- **Rate limit:** Public events (404, search, form) and controller events are limited per name: burst 120, then 2 per second.
- **Chain depth:** Work that triggers an event marks its context with `WithEventOrigin`Events from this carry the origin and depth + 1. From depth 8 onwards, the bus discards them.
- **Size:** `data` must be a maximum of 16 KB, otherwise it only says `{"truncated": true}`.

## Own events from controllers

```go
func (Shop) Checkout(c *site.Context) error {
	// ... Store an order ...
	_ = c.Emit("order.paid", map[string]any{"order": orderID, "total": total})
	return c.Render()
}
```

- The name becomes `custom.order.paid`.
- Format of the name: lowercase letters with points.
- Previews don't send anything.
- `site.FormContext` has the same method.

## Bundles

- **Received:** The interface `tonkago.EventSubscriber` delivers `EventSubscriptions() []tonkago.EventSubscription`, each with `Name`, `Pattern` and `Handle`.
- **Send:** About `bundle.EventHost` (type check on the host): `EmitEvent(ctx, "shop.order.paid", data)`. The host namespaces `document`, `object`, `asset`, `security`, `form`, `mail`, `page`, `search`, `job`, `system` and `custom` are locked.
- **Models** are a comma list of exact names, `bereich.*` and `*`There's a way to check. `tonkago.MatchEventPattern`.
- **Handlers** should be fast, with a timeout of 30 s.
  - Put longer work in your own queue, as it does the
    Automation is done.
  - Because events can arrive several times, the processing must
    idempotent, for example via the `id` of the event.

In the project, this is possible with `tonkago.WithEventSubscription(...)`.

## Studio

- Open **Administration → Logs → Event Log** to review recent activity.
  Combine a technical event name (`document.*` or `form.submitted`), username
  or ID, bundle key, site key and local dates. Both selected days are included.
  A site or bundle filter only matches entries that recorded the corresponding key.
  Expand the details to inspect the original event name, ID and payload.
- Grant `events.view` in Roles & Rights. Non-admin readers also need view
  rights for recorded element paths, including both paths of a move.
  Document entries respect the current website permissions and the
  recorded website when available. Events without an element scope
  require project-wide log access.
- **For admins only:** security events and the state of subscribers (open, error).

### API

- `GET /admin/api/v1/event-log?name=&kind=&element=&before=&limit=`
- `GET /admin/api/v1/event-log/subscribers` (Admin only)

The log endpoint also accepts `user` (current username, case insensitive, or numeric
ID), `bundle` and `site` (exact keys), and RFC 3339 timestamps `from` (inclusive)
and `until` (exclusive). Send the same filters with the last visible ID as
`before` for older events. The optional `username` is resolved when reading
the log. Subscriber payloads remain unchanged.

Manual recycle bin actions emit admin-only `security.recycle_restore` and `security.recycle_purge` events. Failed actions append `_failed`. The log includes the bin ID and actor. Successful restores also include the original element ID, kind and path. Snapshot contents stay out of these events.

## Custom bundle actions and events

A bound host accepts the bundle key followed by a dot and an action.
Use the optional `bundle.ActionHost` with the current opaque access.
Check workspace, role, action and website permissions **before** calling it.
Hooks can veto a request. Events report completed operations. Existing
`bundle.EventHost` callers are supported within their own namespace.

```go
if h, ok := host.(bundle.ActionHost); ok {
    if err := h.BeforeAction(ctx, access, "catalog.export", nil); err != nil {
        return err
    }
    // Run and commit the authorized operation here.
    return h.EmitAction(ctx, access, "catalog.export.completed", nil)
}
```

Use `tonkago.WithHook` or `HookProvider` to inspect `Kind == "catalog"`
and `Action == "export"`. Use `EventSubscriber` for asynchronous reactions.
Custom action hooks are synchronous. Nested calls must forward the original
context. Generated events carry the bundle key and caller ID. Subscribers
must check rights before loading site-specific resources. Keep payloads
minimal, never include addresses, prompts, credentials or provider errors.
Treat events as notifications. The operation and the event log are separate
writes. Consumers should tolerate retries and reconcile missing events.

On the first page, include_bundles=1 requests a list of bundle keys from
retained events accessible to the caller. The list uses the same security,
site and path checks as the rows. The bundle parameter still matches exactly.
