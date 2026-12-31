# Documents: pages, versions, workflows

Documents are everything in the page tree.

| Type | Purpose |
|---|---|
| `document` | page of the website |
| `snippet` | reusable content, for example a footer |
| `email` | e-mail template, see [emails.md](emails.md) |
| `link` | navigation item that points to a page, file or URL |
| `folder` | folder without a page of its own |

## Settings of a page

| Setting | Effect |
|---|---|
| Template | template from `templates/site/documents/` |
| Controller | Go logic of the page, see [controllers.md](controllers.md) |
| Language | language of the page; translations are linked |
| SEO title, SEO description, Canonical, Robots | data for search engines, printed by `{{ .Doc.SeoHead }}` |
| Navigation name, Navigation title, Hide in navigation | how the page appears in `.Navigation` |
| Static page generator | serve finished HTML, with a lifetime in minutes |
| Properties | free values that subpages can inherit: `{{ .Doc.Property "theme" }}` |

Navigation in the layout:

```html
<nav>
  {{ range .Navigation }}
    <a href="{{ .URL }}">{{ .Label }}</a>
    {{ range .Children }}<a href="{{ .URL }}">{{ .Label }}</a>{{ end }}
  {{ end }}
</nav>
```

`.Active` marks the open page and the pages and folders above it.

A **folder** needs no publishing. It appears as soon as a page inside is visible in
the menu, and its `.URL` leads to the first of these pages. The address of the folder
itself redirects there too. In the settings of the folder you set the navigation name
or hide it. Emails and snippets never appear.

`.URL` is the address that visitors see. On a website whose start page is not the top
page, it does not contain the path of the start page. The same applies to
`.Doc.URL`, the canonical link and the redirect after renaming or moving a page.

## The top page

The page at `/` is the root of the page tree. It always stands first and
cannot be moved or deleted, whether it is locked or not. The lock works like on
other pages. Every page is below it. Each website can have its own home page
there; the top page can then stay unpublished.

## Draft, version, published

| State | Created by | Visible to |
|---|---|---|
| private draft | automatic saving, AI assistant | only you |
| version | **Save draft** | everyone with the view right |
| published | **Save & Publish** | visitors |

The private draft is not a version. If it differs from the page the next time you
open it, the studio asks whether you want to continue with it or discard it.

### Versions

You can view, restore, directly publish and delete every version. The newest
version, the last published version, pinned versions and scheduled versions cannot
be deleted.

An hourly job cleans up. By default the newest 10 versions always stay, and older
ones are deleted after 30 days. You change this under **System settings → Versions**
or with an [environment variable](deployment.md#configuration), separately for
documents, assets and objects.

Uploaded files are safe from this job, see [assets](assets.md).

**Compare with** in the version history shows two versions side by side with
the changed texts. Removed words are red, added words are green.

### Schedule

Under **Schedule** you can plan an action for an element at a point in time (UTC):
publish, end the publication, publish a certain version, or delete. The job checks
every 30 seconds.

### Time-limited links

**More > Time-limited link** creates an address that shows a page or an email
without an account, for example for an agency or a customer.

- **Valid until** is the day and time when the link ends, at most 90 days ahead. A
  label and a password of at least 8 characters are optional.
- The address is shown once, right after creating it. TonkaGo stores only a hash.
- Visitors see the saved draft at the moment they open the link. Changes that are
  not saved yet stay hidden, also in embedded snippets. Links inside the page lead
  to the public website.
- Templates find only published pages and objects, and the shared page itself. A
  snippet that somebody placed on the page is shown in its saved state. Galleries show
  the files of their folder that the creator of the link may view.
- Creating, listing and ending links requires the right to publish the page. Any
  user with this right can end the links of others.
- A link has the rights of its creator. It stops working at once when it is ended,
  when the creator loses the right to publish the page or is disabled, and when the
  page is deleted.
- Images and files on the page load through signed addresses that belong to the
  link. Other files stay closed.
- After several wrong passwords the link refuses further attempts for a while.
- Search engines are told not to index the content.

Anyone who has the address, and the password if one is set, can open the content
and pass it on. The hourly job `core:sharelink-cleanup` removes expired links.
Files have the same function, see [assets](assets.md#time-limited-links).

### Edit lock

Whoever edits an element locks it for 10 minutes. The lock is extended while you
work. Others see who is working on it and can take over the lock.
Taking over changes ownership in one database operation. While a different
user holds an active lock, saving, publishing or restoring document content
returns a conflict (HTTP 409). Bundle writes through the same document
services respect this check. Personal autosave drafts stay separate.

After a conflict, preserve your unsaved text, reopen the current version
and coordinate with the other editor before taking over. Avoid editing the
same document in two tabs under one account. Both tabs share a personal
autosave draft until a version is committed.

The document detail response carries `base_version`. When a personal
draft is overlaid, the number follows that draft's original version.
Studio sends this number with save, publish, restore, draft and settings
requests. A stale number returns HTTP 409 (`document_version_conflict`).
Copy local edits before reloading. If an old personal draft is offered,
keep a copy before discarding it to start from the current version.

Clients should send the number they loaded, including zero, then use
the version returned after a successful content write. Older API clients
may omit the number and will skip the comparison. Settings and properties
are separate requests and do not increment the content version by themselves.
See [concurrent editing checks](concurrency.md).

Deletion checks for another editor on the target and its descendants
before running delete hooks. This applies to documents, objects and assets.
The check does not reserve the entire subtree during deletion.

### Recycle bin

Only administrators can list, restore or permanently delete recycle bin entries.
Deletion still requires delete rights for every element in the subtree.
Automatic cleanup and the retention period (30 days by default) are configurable.

Restore folders before their children. Documents, assets and objects use their
original paths and IDs. A missing parent or an occupied destination
leaves the entry in the bin. New document snapshots also record the most specific
website root at deletion. Restore stops if the website has changed. Older snapshots
only have the stored document site ID, which may be shared by nested websites.

### What a restored document contains

New document deletions save the working draft or, when there is no draft,
the published fields. The archive includes editable names, types and data,
including brick settings, plus directly assigned properties. Inherited values
come from the current ancestors. The database commits the archive and the
document tree deletion together. A failed archive leaves the tree in place.

Restoration creates an unpublished document for review. The normal settings
and save services apply the template, controller, navigation, SEO, link and
email settings and validate references. A blank SEO title is valid. Restore
the required controller or referenced resources first if validation fails.
A failed restore retains the snapshot for another attempt. Restore each
language separately. New snapshots reserve their translation group while
in the bin. A duplicate language in that group blocks restoration.

### Restoring links and dependencies

Deleting a page removes its document subtree and the outgoing links stored
on those documents. Linked assets and data objects remain in their own trees.
They only need restoring if they were deleted separately.

Restore referenced files, objects and documents before the pages that need
them. If validation rejects a missing target, restore that target and retry
the page. The snapshot remains available after the failed attempt.

The database takes the original ID from the matching recycle bin entry.
An occupied ID or multiple entries for the same kind and ID block restoration.
Ordinary creation still assigns a fresh ID. References kept by bricks and
bundles can therefore resolve again without rewriting their data. Review
the draft before publishing. References removed at deletion, links already
broken before this update and external records are not reconstructed.

The bin does not archive version history, private autosaves, a separate live
copy when a draft exists, or data stored in a bundle's own tables. Older
entries cannot recover fields or properties never captured. Their old group
numbers may have been reused, so reconnect those translations manually.

## Filter the list of a folder

Open a folder to see its documents as a list or as tiles. **Filter**
narrows them by type, status, tag and modification date. Give the criteria
a name to save them in your profile. A folder has no status of its own, so
a filter by status leaves folders out. The dates count in the time zone of
your browser. The list follows changes that you or others make.

`GET /documents?parent_id=<id>&tag=<id>` returns the children with a tag.

## Workflows

A workflow gives an element a state, for example for an approval. It is defined in
`config/workflows.json` in the data directory (another location:
`TONKAGO_WORKFLOWS_FILE`):

```json
{
  "workflows": {
    "review": {
      "label": "Approval",
      "initial_place": "draft",
      "places": { "draft": "In progress", "review": "In review", "approved": "Approved" },
      "transitions": [
        { "from": "draft", "to": "review", "label": "Send to review" },
        { "from": "review", "to": "approved", "label": "Approve", "right": "publish" },
        { "from": "review", "to": "draft", "label": "Back to the editors" }
      ],
      "element_kinds": ["document", "object"]
    }
  }
}
```

`right` sets the right that the transition needs: `save` (default), `publish`,
`rename` or `delete`. In the example, only users who may publish can approve. An
unknown value prevents the start.

The state helps the team to coordinate. It does not prevent publishing; the
[rights](permissions.md) control that.

## Multiple websites

One installation serves several websites with their own domains, languages, senders
and templates.

1. Create a home page for the new website in the document tree.
2. Set the page up as a website in the context menu (**Convert to home page**): key,
   domains, main domain.
3. Put templates that differ under `templates/sites/<key>/`, with the same paths as
   in the default theme. If a file is missing, the default applies.

`tonkago.WithSiteActions("<key>", …)` registers controllers for a single website.
Details: [deployment.md](deployment.md#multisite-themes).

## Link language trees

Save the two language settings first. Under **More → Translation → Link
existing document**, select the other start page and confirm both paths.
For example, `/DE` can use `de` and `/EN` can use `en_gb`. Their URL
segments need not match the language codes. Both pages must be in the same
site, have the same type and different languages, and be writable by the
editor. The server serializes group changes and rejects duplicate languages.

Use **Open translation** to visit a counterpart. **Unlink** removes the
selected member from the group, preserving both pages and their children.
Unlinking the root does not unlink individual descendants.

For a child page, choose **New document** and the language for an empty
draft, or **Inherit from this document** to copy the saved working content.
The closest linked ancestor determines the destination. With the example
above, creating the English version of `/DE/stories/first` places it at
`/EN/stories/first`. Existing misplaced copies are never moved automatically.
Review them before linking or removing them.

### Translation status

**Localization → Translation status** lists the pages and snippets whose
translation is open. The source is the page in the default language, or the
oldest page of the group when there is none.

| Status | Meaning |
|---|---|
| Missing | no linked page in this language |
| Not checked | linked, but nobody has confirmed the translation yet |
| Outdated | the source was published with other content after the confirmation |
| Up to date | confirmed, and the source has not changed since |

A missing translation can be linked right in the list: drag the page from the
tree into **Translation** or select it there. The page must have the language of
the row and must not belong to another page yet. Existing links can be removed;
both pages stay. Linking needs the right to save both pages.

**Mark as up to date** confirms a translation. This needs the right to save
the translation. A saved draft of the source does not count as long as the
page is online, and publishing the same content again changes nothing. Only the
content counts, not settings such as the SEO title. A website needs only the
active languages that at least one of its pages uses. Pages in another
language without a link are not listed, because their source is not known. The
root page `/` is only listed when it is linked.

API: `GET /translation-status` (`status`, `language`, `document_id`) and
`POST /documents/{id}/translation-check` with the `source_hash` of the list. A
newer source state gives 409.

### Public language switcher

The following template lists the published counterparts within the current
site, including the current page. Preview uses the editor's view rights.
URLs resolve by document ID, so links survive a rename or move.

```html
{{ $pages := .Doc.Document.Translations }}
{{ if gt (len $pages) 1 }}
<nav aria-label="Languages">
  {{ range $pages }}
    {{ $language := .Language }}
    {{ with $.Doc.URL .ID }}<a href="{{ . }}">{{ $language }}</a>{{ end }}
  {{ end }}
</nav>
{{ end }}
```

Both pages must be published before visitors can switch between them.

## Related guides

[Properties](properties.md) · [Notes](notes.md) · [Scheduled publishing](scheduling.md)
