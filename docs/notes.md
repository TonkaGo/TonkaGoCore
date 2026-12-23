# Notes

Use a note to leave a reminder on a document, asset or object, for example
a request to check a caption before publication. Treat notes as shared
editorial information. Anyone who can view the element can read its notes.

## Tasks and review requests

Select **Task** or **Review request** and mention a colleague by writing
`@username` as a separate word. **Mentions of me** filters recent visible
notes. An editor needs Save on the element. A mention never grants access
and does not send an email. To approve an item use a configured
[workflow](documents.md#workflows). A review note alone cannot publish it.

## Add and find a note

1. Open the element and select **Notes**. Choose a type such as content,
   SEO, warning or notice.
2. Enter a title or a description. At least one must contain text. Save.
   The session user is recorded as the author.
3. Open **Communication → Notes**. Select a type or search for a title,
   description, path or username. Open the result to return to the element.
4. Remove a resolved note from the element only when it is no longer needed.
   Adding and removing notes require the Save right on that element.

The overview checks the newest 2,000 entries before applying visibility
rules. It skips missing elements. To find an older note, open its element
directly. If a colleague cannot see it, check the current path and workspace.
A note does not schedule publication or grant additional permissions.

## API

Use `GET /admin/api/v1/notes` for the overview. For one element use
`GET` or `POST` on `/admin/api/v1/elements/{kind}/{id}/notes`.
A POST accepts `{"type":"seo","title":"Check the title"}`.
Append `/{noteId}` for DELETE. Writes require the session CSRF token.
