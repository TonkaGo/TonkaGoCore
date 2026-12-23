# Scheduled publishing

Use an element schedule to perform a single action on a document or
object. Assets have no equivalent schedule. For repeated maintenance,
see [Cron jobs](cron-jobs.md).

## Schedule several pages

Open Schedule on the parent page, or use the document folder overview.
Select **Schedule publication** and check each page's version number before
confirming the date and time. The latest saved version is selected when the
page is checked. Each item has its own result and is checked separately for
publish rights. To change a scheduled item open its own schedule.

## Plan a release

1. Save the changes and review the version you want to release.
2. Open the element schedule, choose an action and select a future date
   and time. Check the time displayed by the browser before saving.
3. Choose **Publish version** to release a specific reviewed revision.
   For example, pin version 12 if editors will start version 13 before
   launch. A regular publish uses the current working state at execution.
4. For a temporary campaign, add a separate unpublish action for its end.
   Review both rows. Remove or change pending actions if the date moves.

| Action | API value | Required element right |
| --- | --- | --- |
| Publish current changes | `publish` | Publish |
| Publish a specific revision | `publish_version` | Publish |
| Take offline | `unpublish` | Publish |
| Delete the element | `delete` | Delete |

Use unpublish when a page should remain available to editors. Deletion is
a separate operation. Viewing schedules requires View. Save alone cannot
authorize a future publication. The scheduler checks the planning user's
current permissions again when the action becomes due.

## Check a missed release

Check the time zone, status, selected version and the user's current site
and workspace access. Review the scheduler log and verify that the scheduler
is running. Resolve the cause and check the public state before scheduling
another action.

## API

Use `GET` and `POST` on `/admin/api/v1/elements/{kind}/{id}/schedules`.
Use `PUT` or `DELETE` with `/{scheduleId}` for an existing entry.
Supply an explicit offset with the time and a CSRF token for writes.

```json
{"action":"publish_version","scheduled_at":"2030-09-01T09:00:00+02:00","version_number":12}
```
