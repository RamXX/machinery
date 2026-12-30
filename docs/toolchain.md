# Tool selection and reproduction

From a full checkout use Node with built-in fetch and recursive directory APIs,
the Go version in `go.mod`, Git, Java, Make and tar. Modelith and nd release
archives cover macOS and Linux on amd64 and arm64. Jars and XState are portable.
The [lock](../internal/version/toolchain.json) selects individual files,
checksums and platform variants. For Node use 22.14 or later with stable recursive directory APIs.
The [contract](formats.md#168-tools) describes
which changes need new evidence.

```sh
make tools                    # online setup, also the explicit update workflow
make tools-ci                 # compile local CI helpers without running scans
make tools-check              # live report, exits nonzero on unresolved drift
make tools-update             # try each managed upgrade against the real CLI
make build
export MACHINERY_TOOLS="$(cd .bin/current && pwd -P)"
export PATH="$MACHINERY_TOOLS:$PWD/.bin:$PATH"
machinery formal tools --check
```

Run setup separately from builds. Make captures the physical tool directory
when it starts. Renew the two exports after an update. Older installations in
`.bin` stay untouched. Check the lock diff and rerun `make check`, `make formal`
and the native suite before integrating an update. Review any changed solver
results, trace bindings or runtime evidence with the change that caused them.
Do not accept a new baseline just to accommodate a dependency.

## Checking currency

Schedule `make tools-check` in the checkout every day at 06:00 UTC, for example
with `0 6 * * * cd /path/to/machinery && make tools-check` on a UTC scheduler.
No scheduler is installed. Investigate any failed job or gap longer than 24 hours.
Every clean `make assurance` starts a live check. Run `make tools-release` again
immediately before tagging. Release accepts no cached verdict. A network error,
unknown digest, unsupported platform, older installation or unvalidated release
blocks it. Ordinary checks and model runs never discover releases.

The resolver compares numeric version components across majors, drops draft and
prerelease records, and accepts only stable numeric names. It uses release assets
for binaries, upstream GA and platform filters for runtimes, npm integrity for
the dependency-free XState package, Go module sums for CI commands, and OCI
manifest digests for images. Major release paths are derived for Go commands.
The Modelith refusal control stays fixed. When the latest major is outside the supported range,
update tests the newest compatible patch and reports the incompatible major. Conflicting release records or
a republished digest fail verification. A missing upstream checksum cannot
promote a new artifact. A changed checksum for an installed tool set or cached
archive stops installation. Inspect the affected files and deliberately quarantine
the damaged copy before reinstalling.

The installer stages each change with the previously passing selections. It builds
the CLI with the candidate lock and exercises generation, model lint, XState
conformance, formal tools, TLC and Alloy checks with mutations, and a real local
nd vault in temporary directories. CI module selection checks compilation and
embedded module identity. Run `make tools-ci` before checking release currency.
It builds a versioned set under `.bin/ci-tools` using the Go module proxy.
The check reports absent or different CI installs as unverified. Only the
separate CI job runs the scanners. Successful
tools can advance when another candidate fails. Failures are reported and the
failed entry retains its last lock. Artifacts are stored under `.bin/artifacts`.
`.bin/current` switches by rename to a fingerprinted directory under `.bin/sets`.
The lock file and symlink each use a rename, with rollback on a failed switch.
If interrupted between renames, inspect `.bin/.tools-lock`, verify no update is
active, remove only an abandoned empty lock directory and run `make tools-frozen`.

## Historical runs

Check out the recorded revision in a separate worktree. Use that revision's
instructions for versions before the lock existed. For revisions with the lock,
`make tools-frozen` downloads only locked files on a cache miss. For offline use
bring the relevant `.bin/artifacts` cache, the Go module cache and recorded system
tools. `make tools-offline` installs only from local inputs. `make tools-replay`
also checks the recorded native test platform and host versions. It refuses a
different host instead of calling it a reproduction. Rebuild with `make build`,
renew the exports above and run `machinery formal check --verify`. Compare
different runtimes explicitly. The CI and CRM environments require their own
browser, container and scanner checks.

For an isolated catalog test, `node ci/tools.cjs update --catalog FILE` uses local
artifacts only. The JSON file has `observed` (ISO date-time within 24 hours),
`platform` and `releases` keyed by tool, each an array of normalized release
records with `version`, optional `draft` and `prerelease`, and the corresponding
asset, distribution or digest metadata. A catalog never establishes online
freshness and is rejected by `release`.

## Inventory observed on 2026-12-29

The following is a historical comparison on darwin/arm64, with Linux image
indexes. Consult the lock for executable choices after this observation. A
subsequent GitHub metadata request returned HTTP 403. The first observation
and previously verified files allowed local testing. The later check did not
establish freshness.

| Official source | Installed or previous lock | Stable observed | Selection and compatibility |
|---|---|---|---|
| [Modelith](https://github.com/stacklok/modelith/releases) | 0.6.0 | 0.6.1 | 0.6.1 passed lint and generation. Minimum 0.6.0. Refusal control 0.5.0. |
| [XState](https://registry.npmjs.org/xstate) | 5.33.4 | 5.33.5 | 5.33.5 passed conformance. Supported from 5.33.4 through v5. |
| [nd](https://github.com/paivot-ai/nd/releases) | 0.11.0 module | 0.11.0 | Verified release archive, local init and JSON listing. |
| [Alloy](https://github.com/AlloyTools/org.alloytools.alloy/releases) | 6.2.0 | 6.2.0 | Retained existing SHA-256. Upstream release has no asset digest. |
| [TLC](https://github.com/tlaplus/tlaplus/releases/tag/v1.8.0) | 1.7.4 | 1.8.0 | Selected 1.8.0 after adapting its named temporal violation. The shop fixture's M4 reproduced the original incomplete result. |
| [Go](https://go.dev/dl/) | 1.27.5 | 1.27.5 | Host, module minimum 1.27.5, includes gofmt, vet and test. |
| [Node](https://nodejs.org/dist/index.json) | 26.15.1 | 26.15.1 | Host used by installer and conformance. |
| [npm](https://registry.npmjs.org/npm/latest) | 11.21.3 | 12.2.3 | External manual install option. The installer verifies the tarball directly. |
| [OpenJDK GA](https://api.adoptium.net/v3/info/available_releases) | 21.0.13.1 | 27.0.1.1 | Host. Formal evidence here uses 21. Test newer JDKs in isolation before changing replay targets. |
| [Git](https://github.com/git/git/tags) | 2.98.0 | 2.98.0 | Native revision and fixture operations. |
| [GNU Make](https://ftp.gnu.org/gnu/make/) | 3.81 | 4.4.1 | Host, targets tested on 3.81. |
| [bsdtar](https://www.libarchive.org/downloads/) | 3.5.3 | 3.8.12 | Host archive reader. GNU tar uses its own feed. |
| [bd](https://github.com/steveyegge/beads/releases) | 1.4.2 | 1.4.2 | External backlog integration and tests. |
| [govulncheck](https://proxy.golang.org/golang.org/x/vuln/@v/list) | 1.10.0 | 1.11.0 | CI lock updated after compilation. No scan in this comparison. |
| [Gitleaks](https://github.com/gitleaks/gitleaks/releases) | 8.30.1 | 8.30.1 | CI lock retained. No scan. |
| [Docker CLI](https://github.com/docker/cli/tags) | 29.10.2 | 29.10.2 | Host, version only. |
| [Dagger](https://github.com/dagger/dagger/releases) | 1.0.0 | 1.0.0 | CLI version only. The [engine manifest](https://registry.dagger.io/v2/engine/manifests/v1.0.0) confirmed the pinned OCI index digest. No engine was started. |
| [Go image](https://hub.docker.com/_/golang/tags) | 1.27.5 | 1.27.5 | Registry digest agrees with Linux build pin. |
| [Postgres image](https://hub.docker.com/_/postgres/tags) | 17.12-alpine | 19.0-alpine | Retained 17.12 pending a separate CRM validation. Review data directory, tmpfs mount and stack labels before a major upgrade. |
| [Chrome stable](https://versionhistory.googleapis.com/v1/chrome/platforms/mac_arm64/channels/stable/versions?pageSize=1) | 159.0.8154.113 | 160.0.8195.45 | Host browser for CRM. The browser job was outside the local comparison. |

For host upgrades install the vendor's release for the platform in a separate
environment, put the chosen tools first on PATH, rerun the applicable checks and
review the `replay` entry before updating it. For an image, validate the exact
platform and digest with the registry, change its lock entry and exercise the
relevant isolated CI or CRM job. Discovery reports these gaps. It does not
modify the host or authorize a container migration.

The govulncheck observation used the official Go module proxy. Ongoing
discovery uses the [upstream tags](https://github.com/golang/vuln/tags)
to see future module majors, then checks the corresponding Go module sum.
The npm version list is filtered for stable releases, including major versions.

The host shell and utilities such as sed, awk, grep, file commands and date
follow the operating system. Perl and curl appear in optional manual CRM
walkthrough commands. They are outside the automated tool set. The two Go
modules and their sum files cover product libraries and the testscript library.
Dependabot's existing Monday schedule covers those modules. The Machinery
version itself changes only at release.
