# Reproduce the badges

The [report](assurance/report.json) names the commit behind both badges. The green
badges describe that run even when main moves on. Run `make assurance-check` in a full
clone with Node and Git to compare that commit with your checkout. It allows only the
report and its two SVGs to change. It also regenerates the expected SVGs in memory,
including a digest of the report. This checks consistency. Anyone who can change the
repository can change the report. Use a trusted checkout and rerun the checks for
independent evidence.

## Run locally

Use the Go version in `go.mod`, Node, npm, Java 21, Git, bd, Chrome or Chromium,
Docker with a local Unix socket and the Dagger CLI (tested with 1.0.0).
Run `make tools-frozen PROFILES=native,ci,crm` and `make tools-ci` to install the locked tools. A clean `make assurance` starts with the live
[release check](toolchain.md), which blocks on reported drift. A full run needs network access to fetch pinned tools and
images, module dependencies and current vulnerability data.

| Target | What a pass establishes |
|---|---|
| `make check` | The working tree builds, passes formatting and vet, and passes Machinery's own design and architecture checks. |
| `make ci` | One clean revision passes those checks, CRM vet, govulncheck for both modules and Gitleaks on history reachable from HEAD. Both modules build and pass vet on Linux. |
| `make verify` | TLC and Alloy reproduce the root models. The native suite exercises the CLI and checks refusal without independent review. CRM landing runs the service with Postgres and a browser, verifies its receipts and tries controlled mutations. |
| `make assurance` | CI and verification passed together at one revision. Both sets of obligations were fully proven by the recorded runs and the probe killed every mutation it attempted. |

Run `make assurance BASE=<accepted-commit>` on a clean candidate. The CRM comparison
defaults to the previous commit. Use `JOBS=4` or adjust the parallelism to suit the
machine. Watch the log path printed at startup. Expected failures inside the mutation
probe show the suite catching deliberate faults. Look for the final probe and landing
summaries. The log stays under `.bin/` and its SHA-256 goes in the report. Retain it
before `make clean` if you need it later. Receipts and ledgers stay local.

Review the three generated files in `docs/assurance/`. Run `make assurance-check`,
commit those files alone, then check again. A new code or documentation change needs
a fresh run. No hosted runner updates the badges. A vulnerability scan describes the
database available at run time. Repeat it periodically and before release.
Linux receives a build and vet check. The end-to-end result applies to the native
platform shown in the report.

## Docker boundary

Run only trusted code on a development machine. Dagger's pinned engine runs as a
**privileged** container with a private cgroup namespace, 3 CPUs, 4 GiB of memory and
a process limit. It has network access. The engine gets no host bind mounts, Docker
socket, published ports or persistent cache. The CLI uses a temporary home and an
explicit engine ID. Only an archive of the tracked module sources and build inputs
enters the Linux job. The engine is removed before native verification begins.

The CRM gets a separate Postgres 17 container limited to 2 CPUs and 1 GiB with
temporary data and a Docker-assigned port on 127.0.0.1. The outage test pauses that
container by ID. Both jobs remove only their own IDs on exit or a trapped signal.
Downloaded images can stay cached. Neither job switches contexts, prunes Docker
resources or starts a shared engine. After a power loss, inspect
`docker ps -a --filter label=machinery.ci` before removing any leftover by ID.
