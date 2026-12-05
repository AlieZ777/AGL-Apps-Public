# Changelog

## 0.5.5 (Public edition)

- Publish the BetterMEB ARM64 edition with navigation integration, packaged
  defaults, configuration loading and managed request cleanup.
- Include public installation instructions and the BetterMEB application source address.

## 0.5.3

- Continue polling when a maneuver is removed or replaced during a rapid turn
  direction change, so the next confirmed turn can replace the old light request.

## 0.5.2

- Average the last three consecutive valid speed readings before calculating
  follow distance in 10 km/h bands. Use a 20-second lead through 90 km/h and a
  30-second lead above it, with a 50–2000 meter adaptive distance range.

## 0.5.1

- Require an explicit navigation stage. Skip missing, null, empty or unrecognized
  stages and continue polling, including the final pre-POST recheck.

## 0.5.0

- Use a 20-second adaptive follow lead through 90 km/h and a 30-second lead
  above 90 km/h, retaining follow distance limits and fallback; execute remains
  an immediate stage.

## Unreleased

- Keep repeat-mode CarPlay requests while their exact queue item remains present,
  avoiding three-second revoke/recreate interruptions during execute and across
  follow-to-execute. Replace only after service-side removal; retain one-shot
  holds, cleanup ownership, retry cadence and the original turn-window limit.
- Merge main boot startup/failure cadence into the Go monitor without restoring
  the deleted Python CarPlay implementation; retain no-receipt audit evidence
  and stop with exit 78 when known request cleanup requires recovery.
- Remove the duplicate Python CarPlay monitor/tests; root launchers are Go-only.
- Move the standalone manual Python trigger, dependencies, tests and builder to
  python-trigger/ with independent usage, rollback, packaging and CI.
- Migrate default runtime to standard-library Go and static ARM64 packaging.
- Preserve real-purpose request shape, Location ownership and v1/v2 recovery.
- Normalize CarPlay distance units/reject invalid values and retain semantic max window across refreshed ids.
- Document repeat/one-shot policy and separate registry credentials.

- Add Python 2.7/3 CarPlay navigation monitoring through the existing
  `simplenavigation` HTTP service; default to read-only polling.
- Reuse real-purpose selection, relative references, durable Location identity
  and standalone rollback; preserve the existing manual commands.
- Add one-pulse-per-current-maneuver lifecycle, source revalidation, interruption
  cleanup, local HTTP regression tests, launcher and release packaging.

- List all purpose pages and inspect service state with read-only commands.
- Select navigation turns with `--direction left`, `--direction right`, `左转`,
  or `右转`, matched against live service metadata.
- Submit the service's real purpose name and relative URI.
- Save the POST response's `Location` before parsing its body, and clean up only
  that queue item after a bounded hold.
- Support minimal Python 2.7 images with curl and vendored CPython parsers.
- Retain legacy v1 state cleanup, default dry runs, and explicit state files.
- Add loopback tests, an opt-in remote Python harness, CI, and reproducible
  runtime package contents.
