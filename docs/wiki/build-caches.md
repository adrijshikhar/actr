Newer than v0.5.0. Read from the code.

# Build caches: own Go, npm and pnpm caches for jobs

## Short answer

- With `cache.isolate: true`, jobs get their own Go, npm and pnpm caches. So jobs do not fill or break your own caches.
- It is off by default. Then jobs use the caches of your user, and actr sets no cache variable.
- The limits are all 0 (off) by default. A limit above 0 means: actr cleans up when no job runs.
- actr never deletes the computer's own caches by itself.

## Settings

Without `repos:` in `config.yaml`, `cache:` is at the top level. With `repos:`, also when it lists only one repository, it is under `global:`. A repository has no `cache:` of its own.

```yaml
cache:
  isolate: true        # jobs get their own caches; default false
  dir: _cache          # default <config-dir>/_cache
  include: [go-build, go-mod, npm, pnpm]   # default: all four
  max_disk_mb: 20000   # 0 = no limit (default)
  max_age_days: 0      # 0 = no limit (default), at most 3650
  min_free_gb: 0       # 0 = no limit (default)
```

A relative `dir` must stay inside the config folder. A `~` at the start is refused; write the full path. Each cache is in `<dir>/global/<kind>`. Give these caches a folder of their own: actr deletes what is in `<dir>/global/<kind>`, and two daemons must not share it.

A change counts from the next job on. You do not have to restart the daemon.

The web page has the switch and the size limit under Settings > Storage. When you switch separate caches on there and the file has no `max_disk_mb`, the limit is set to 20 GB. An empty limit field means no limit.

## What a job gets

| Kind | Variables |
|---|---|
| `go-build` | `GOCACHE` |
| `go-mod` | `GOMODCACHE` |
| `npm` | `npm_config_cache` |
| `pnpm` | `npm_config_store_dir` (pnpm 9 and 10), `pnpm_config_store_dir` (pnpm 11) |

A value from the `env:` of the workflow or the job wins. Write `GOCACHE` and `GOMODCACHE` in capitals, as Go reads only those. In the `env:` of one step, or in `GITHUB_ENV`, use exactly these names, for pnpm both. Only jobs that run on this computer get these variables, not jobs with `container:` or on the Docker driver. When actr cannot create one of the folders, it writes a warning and the job uses your own cache of that kind.

## Above a limit

actr cleans up only when no job runs: it looks after each job and every 5 minutes. It takes a whole cache, never single files from it: it renames the cache first and deletes it afterwards. A job that starts meanwhile gets a new one. With `repos:` it does not wait; without, actr asks for the next job when the clean-up is done. The limits also work with `isolate: false`.

| Limit | What is deleted |
|---|---|
| `max_disk_mb` | When the caches are larger than this: whole caches, in this order: `go-build`, `npm`, `pnpm`, `go-mod`, until 85 % of the limit is reached |
| `max_age_days` | Finished job folders older than this, and the `go-build` and `npm` caches in which no file was written for that long |
| `min_free_gb` | When the disk has less free space than this: finished job folders first, then whole caches in the same order |

## Your own caches

actr never deletes the computer's own Go, npm or pnpm caches by itself. Only `actr cache clean --include-host-go-cache` runs `go clean -cache`, and only when you type it.

## Commands

```
actr cache status                  # sizes of the caches, old job folders, logs and history
actr cache clean --dry-run         # show what would be deleted
actr cache clean                   # delete the caches of actr
actr cache clean --kind go-build   # delete one kind only
```

`--json` works with `status` and `clean`. `actr cache clean` does not start while a job runs. A cache that cannot be deleted, or that is a link, is reported; the others are still deleted.

## Known limits

- Docker jobs do not get these caches. A workflow can mount a folder or volume itself with `container.volumes`. Not tested.
- Cargo is left out: two jobs of one repository that share one target folder can run each other's program.
- npm 11 and 12 print one warning line, `Unknown env config "store-dir"`, because pnpm 9 and 10 need that name. An `include` without `pnpm` stops it.
- `--include-host-go-cache` keeps new jobs away for 30 seconds only. A job that starts while Go still deletes can fail.
- `actr cache status` measures the history in the config folder, not in a folder set with `--runs-dir`.
- A relative work folder counts from the config folder here. `actr run` without `repos:` puts it into the folder in which you start it, so start it in the config folder.
- All repositories of one runner share these caches.
- The first job after you switch this on downloads and builds everything again.
- When `min_free_gb` cannot be reached, each clean-up empties the caches again.
