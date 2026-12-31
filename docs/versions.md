# Version numbers

A version names the year and the month of a release, followed by a counter for
corrections: `2026.12.0`, then `2026.12.1`. All parts of TonkaGo use this format.

| Part | Where you see the version |
|---|---|
| Core | `tonkago version`, image `ghcr.io/tonkago/core:2026.12.0` |
| Studio | `tonkago version --check`, image `ghcr.io/tonkago/studio:2026.12.0` |
| Bundles | **System settings → System health** in the Studio |

Core, Studio and all bundles started together with 2026.12.0. A correction raises
only the part it belongs to, so the last number can differ. Studio and bundles
name the lowest versions they need, and `tonkago version --check` compares them.

## Beta versions

During development a part carries the next version with the suffix `-beta`, for
example `2026.12.8-beta`. The number stays the same until all changes are tested.
Then the release `2026.12.8` follows without the suffix. A beta has no tag, no
image and no entry in the update check. It counts as older than its release.

## Versions in go.mod

Go puts every major version above 1 into the import path. With 2026 as the major
version, all imports would change each year. The Go modules therefore carry year
and month as their minor version:

| Release | Go module |
|---|---|
| 2026.12.0 | `v1.202612.0` |
| 2026.12.1 | `v1.202612.1` |
| 2027.3.0 | `v1.202703.0` |

```bash
go get github.com/TonkaGo/TonkaGoForms@v1.202612.0
```

Both tags are on the same commit. In a project based on the Skeleton,
[`tonkago update`](deployment.md#updating-tonkago) finds the versions for you.

## Before 2026.12.0

The versions up to `v1.0.0-rc.16` were test versions. Update from them as usual.
