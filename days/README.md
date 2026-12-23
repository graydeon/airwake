# days

Runs the engine over the adsb.lol archive on GitHub runners, one job per day. A job streams its day, keeps the results and stores none of the archive.

The engine is `airwake day`, described in the [main README](../README.md). `days/engine` is the only file here that knows that command.

## Every day

The workflow runs itself daily over the last 14 days. Only days that are new, failed or changed in the archive run, so most days it does one. adsb.lol publishes a day up to a few days late; until then its line says `notrun` or `noarchive`.

## Run a range

Actions tab, "days", "Run workflow", or:

    gh workflow run days.yml -f from=2026-12-19 -f to=2026-12-21

One range is at most 256 days, all in one year. Start the next range when the last one has finished: GitHub keeps only one run waiting and cancels any other.

Running a range again only runs days that failed, whose archive files changed, or that an older engine did.

## Rerun one day yourself

Fork the repository, enable Actions in the fork, and run the workflow with the same day as `from` and `to`. The result goes to a release in your fork. Without GitHub runners, on Linux with `gh` signed in, `jq`, `curl` and Go 1.27:

    days/engine build
    days/pick 2026 | grep ^2026-12-21 | days/run out

The same day and engine give the same `out/2026-12-21.tar.gz`, byte for byte, with the same versions of tar and gzip.

## Results

Release `days-2026` holds one `DAY.tar.gz` per day, and `health.txt`. Runs started by a push go to `days-test` instead.

`health.txt` has a line for every day of the year so far:

| Status | Meaning |
|---|---|
| ok | read in full |
| thin | read in full, but under 70% of a usual day in file size, aircraft or points; not a quiet day |
| failed | tried, no result; the reason is on the line |
| notrun | in the archive, not tried yet |
| noarchive | the archive has no usable release |

"Usual" is the median of the days within 15 either side.

## Which files are read

`days/pick YEAR` prints them: date, series, bytes, URLs in order. It takes prod, or staging when prod is more than 5% smaller. It passes over releases with a missing or short part, and those listed in `days/damaged.txt` because they could not be read, and says so.

## Changing this

`days/test` checks the scripts offline. Pushing a change to a branch runs three days, the middle one with a deliberately broken URL, and passes only if that day is reported as failed.
