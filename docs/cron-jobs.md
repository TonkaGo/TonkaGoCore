# Cron jobs

Cron jobs perform recurring work, such as dispatching queued messages.
A [publication schedule](scheduling.md) describes a single action on a
specific element. A recurring worker can process many due actions.

## Inspect a job in Studio

1. Open **Administration → Maintenance → Cron jobs**.
2. Find the registered name. Check the interval or daily time, current
   status and recent runs. Check the server time zone for daily jobs.
3. Review the log before a manual start. Check whether the last run
   already sent messages or changed data. Avoid duplicate deliveries.
4. Start the job only with the required rights. Refresh the status and
   check the result. A start confirmation only acknowledges the request.

Core jobs require an administrator. Bundle jobs use the permissions
declared by their bundle. If a job is missing, check that the bundle
was compiled into the project and registered at startup.

## Operations

The scheduler skips overlapping executions of the same job. The in-memory
history contains up to 200 entries and is lost on restart. For longer
investigations consult the [event log](events.md) and server logs.
On multi-instance deployments verify which instance holds leadership.
Check database connectivity and any required provider configuration.

## Register a bundle job

Use `bundle.CronJobProvider`. Set exactly one of `Every` for a recurring
interval or `DailyAt` for a server-local time in `HH:MM` format. Use a
stable name and honor context cancellation. Record progress for long
operations and make retries safe. Recheck role and site access for work
queued by a user. See [bundle development](bundles.md) for examples.
