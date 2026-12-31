# Security updates

## Which versions get fixes

Only the newest version of each part receives security fixes. A fix raises the last
number, for example from 2026.12.2 to 2026.12.3, and contains as little else as
possible. Keep your site on a current version, so that such a step stays small.

## How you hear about it

Once a day the server compares its versions with a
[public list](https://docs.tonkago.com/security.json). When an installed part has a
known security hole, every administrator gets a notification in Studio. The request
contains no version, no address of your site and no key.

A second [list](https://docs.tonkago.com/releases.json) names the newest version of each
part. When a part has a newer version, administrators see it on the dashboard and as a
symbol in the left bar of Studio. Security updates are marked there. The hint disappears
after the update.

Install the fix:

```bash
tonkago update --check   # shows the new versions
tonkago update
```

The update makes a backup first. [Bricks](project-tool.md#security-updates) are
files of your project and have their own command, `tonkago bricks update`.

If the server cannot reach the internet, the jobs `core:security-notices` and
`core:update-check` show an error under **Cron jobs**. Set `TONKAGO_SECURITY_NOTICES=off` in that case, which turns off both
lists, and watch
the [releases](https://github.com/TonkaGo/TonkaGoCore/releases) yourself.

## Report a security hole

Do not open a public issue. Use **Security → Report a vulnerability** in the
repository on GitHub. Only the maintainers can read the report. Name the version, the
steps and what an attacker gains.

## For maintainers: publish a fix

1. Confirm the report and open a draft advisory in the repository. Work in its
   private fork, so that the fix does not reveal the hole before the release.
2. Add a test that fails without the fix. Look for the same mistake in the other
   repositories.
3. Release the next number, as described in [Git](git.md). Start its changelog entry
   with **Security**.
4. Publish the advisory with the fixed version. The Go advisory database takes it over,
   and `govulncheck` warns every project with its own code.
5. Raise the part in `static/security.json` of TonkaGoDocs:

   ```json
   { "core": "2026.12.3", "shop": "2026.12.1" }
   ```

   The keys are `core`, `studio` and the keys of the bundles. The value is the version
   that closed the last hole. For a brick, change `security.json` in TonkaGoBricks.

Do step 5 last. The notification tells the world that a hole exists, so the update has
to be there already.

A workflow checks the dependencies of all repositories every day and fails when a new
hole becomes known.
