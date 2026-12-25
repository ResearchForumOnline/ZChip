# ZChip Server on Windows — service notes (skeleton, honest)

**Status: the Windows build is compile-verified only.** It was
cross-compiled from Linux (`GOOS=windows go vet` clean) and has
never run on a Windows machine in this project. Everything below
is the operator path, written down so the first Windows deployment
is a procedure, not an improvisation.

## What the binary is

`zchip-server-windows-amd64.exe` is a plain console executable
built only from the Go standard library. It does **not** register
itself as a native Windows Service: the service-control-manager
integration (`golang.org/x/sys/windows/svc`) is not part of the
standard library, and this project's builds are stdlib-only so
they stay reproducible offline. Do not let anyone describe the
Windows build as a "native Windows service" until that changes.

## Running it always-on, in order of preference

1. **Task Scheduler (no extra tooling).** Create a task:
   - Trigger: *At startup* (or *At log on* for a per-user install).
   - Action: `zchip-server.exe serve -config C:\ProgramData\ZChipServer\config.json -data-dir C:\ProgramData\ZChipServer`
   - Settings: *Restart on failure* (3 tries, 1 minute), *Run whether user is logged on or not* for the startup variant.
   - Stop behaviour: Task Scheduler's stop sends a terminate; the
     binary also handles Ctrl+C / console close as a graceful
     shutdown signal on a best-effort basis.
2. **A service wrapper** (e.g. NSSM or WinSW) pointing at the same
   command line, with the wrapper configured to send a graceful
   stop and to append stdout/stderr to the data directory's log.
   The binary already writes its own `server.log` in the data
   directory, so wrapper logging is a backup, not the record.
3. **Manual / foreground** for evaluation: run it in a console;
   Ctrl+C shuts it down gracefully (exit code 0, shutdown line in
   the log).

## Layout on the host

```
C:\ProgramData\ZChipServer\
  config.json            (copy config.example.json, edit paths)
  certificates.json      (ships empty; issue from
                          certificates-p8.issuable.json deliberately)
  calibration.json       (written by your calibration runs)
  zchip-mind.v14         (agent weights, when the artefact lands;
                          or set agent_weights_path in config)
  decisions.jsonl        (router decision log, local only)
  server.log
```

## Endpoint

`http://127.0.0.1:38115` by default — `/healthz`, `/api/status`,
`/api/metrics`, `/api/route`, `/api/scrub`. Loopback only; the
config loader refuses a non-loopback bind. For monitoring from
another host, tunnel it (SSH / your own proxy); do not ask the
binary to bind the LAN.

## Known Windows gaps (logged, not hidden)

- No SCM integration (above) — no `sc.exe create` path yet.
- No Windows runtime test has been performed in this project;
  the tray edition has the same caveat (PACKAGING.md).
- Signal semantics: SIGTERM does not exist as a console signal on
  Windows; graceful stop there means Ctrl+C, console close, or
  the wrapper/task ending the process — only the first two are
  graceful.
