# Documentation update log

This log tracks the evolution of the knowledge base: page additions,
deprecations, and structural refactors. It does not track software releases
or implementation milestones; repository changes belong in the commit history.

## 2026-12-27

* **Update**: Noted in the local builds guide that container preflight rebuilds
  set `OFFLINE_BUILD=1` to run `rpmbuild --rebuild` without network access.

## 2026-12-26

* **Update**: Fixed the release archive filename in the submitting-builds guide
  to match GoReleaser's lowercase `<os>_<arch>` naming (`linux_amd64`).
* **Update**: Noted in the webhook integrations guide that the generated
  `.copr/Makefile` appends `cargo vendor` output to `.cargo/config.toml`.

## 2026-12-23

* **Update**: The quick start and the debugging guide say how `build watch` and
  `build submit --watch` report a failed or canceled build, and how to wait for
  the build a push triggers.
* **Update**: The debugging guide covers builds whose logs Copr already pruned.
* **Update**: The agent contract and the CLI grammar describe what `--fields`
  selects.
* **Update**: The agent contract says where the skills are written and how their
  commands are checked.
* **Update**: The CLI grammar covers Copr web URLs as references and how
  `copr-cli` verbs are handled.
* **Update**: The agent contract says how MCP tiers are assigned and enforced,
  how tools take arguments, and how a failed command is returned.
* **Update**: Quoted the descriptions of the quick start, manifest and
  contributor guides. An unquoted colon made their front matter unreadable, so
  the rendered pages lost their type, status and description.
* **Update**: ADR 0008 and the quick start no longer say that a chroot past its
  distribution EOL refuses builds: the catalog lists only chroots the instance
  still builds for.
* **Update**: The submitting-builds guide says to keep `--from` sources inside
  the spec directory, and which backends need a trusted spec.
* **Update**: The submitting-builds guide says that `--chroot` applies to SRPM
  uploads, and the upstream sources page records that the swagger can name a
  request field the server does not read.
* **Update**: The manifest guide lists `runtimeDependencies` as readable, now
  that the API returns it.
* **Update**: Rewrote the rpm-upload section of the submitting-builds guide for
  the tarball request format: repeatable `--rpm`, package identity read from the
  RPM headers, and the local `--sha256` check.
* **Update**: The manifest guide covers `cloneUrl` for building a DistGit source
  from a fork.
* **Update**: The local builds guide explains how the two runs of a container
  preflight hand over the SRPM and the repository files.

## 2026-09-20

* **Creation**: Added a "Triggering a rebuild without a forge hook" section
  to the webhook integrations guide, covering `coprctl integration trigger`, the `COPRCTL_WEBHOOK_SECRET`
environment override, the receiver's bare-OK
  answer, and the release-guarded GitHub Actions pattern. The migrating guide
  points at the manual trigger for the stable-tag-only case.

* **Creation**: Added ADR 0009 and the usage guide "Credentials from the
  environment" (`docs/usage/environment-credentials.md`), covering the
  `COPRCTL_*` variables, the `COPR_*` CI fallbacks, the mandatory login for a
  token, live username resolution, and the rule that `auth login` is the only
  path that persists ephemeral credentials. Both are linked from their section
  indexes.
* **Update**: `COPRCTL_CONFIG` accepts a coprctl TOML config as well as a
  `[copr-cli]` block, resolving the profile the way the file does. ADR 0009 and
  the environment-credentials guide describe both forms and the selection rule.
* **Update**: Rewrote the GitHub Actions submit example in the
  submitting-builds guide to read credentials from the environment instead of
  piping them into `auth login`, so a CI job no longer writes a config file.
* **Update**: Applied the relay OKF wiki learnings to the doc site: the
  maintainer guide no longer points at the private `.agents` reviewer card,
  the bundle index links the repo-root changelog so relative links resolve
  both on GitHub and in the rendered site, and a new "Upstream sources"
  reference page records the permitted public sources behind the API.
* **Creation**: Added `docs/reference/upstream-sources.md` as the provenance
  ledger for the upstream Copr source, copr-cli, and staging probes, linked
  from the maintainer ground-truth section and the reference index.
* **Curation**: `make check` now runs a `make docs` hygiene gate (no
  `.agents` or absolute paths, no `file://` links, changelog link shape,
  and unbroken relative bundle links).
* **Fix**: Replaced the em-dash placeholders in the terminology table with
  `none`, per the no-em-dash invariant.

## 2026-09-19

* **Update**: The webhook integrations guide covers template specs and Rust
  workspaces (the `make_srpm` layout, version rendering, vendoring for
  offline builds, and the upstream protocol), including pre-release tag
  semantics. The submitting-builds guide covers the copr-cli SRPM-upload
  migration and a GitHub Actions snippet for CI submits.
* **Creation**: Added two usage guides: "Migrating a project to webhook
  builds" (`docs/usage/migrating-to-webhooks.md`), covering the
  hand-submitted to tag-driven move with source conversion and EOL chroot
  cleanup, and "Packaging a Rust workspace for Copr"
  (`docs/usage/rust-workspace.md`), an end-to-end template-spec flow from an
  empty workspace to the first tagged build. Both are linked from the usage
  index.

## 2026-09-01

* **Update**: Documented the breaking machine-output shapes in the CLI
  grammar: collections stream one object per line under `--output jsonl`,
  `build submit` returns a JSON array even for a single build, and build
  output carries `source_package` with the server rollup instead of the
  `packagename`/`source_type`/`builds` keys. The submitting-builds guide
  notes the array applies to every submit, not just URL.
* **Creation**: Added the "The copr.yaml manifest" guide
  (`docs/usage/manifest.md`) documenting the full settings schema, the
  declared-only apply rule, the declared-vs-zero family, and the three
  treatment classes (readable and reconciled, create-only, write-only).
* **Update**: `monitor` now requests and renders the per-chroot log URLs,
  backend log URLs, and integer `status` that `/monitor` exposes via
  `additional_fields[]`, and accepts `:dir` side-repo monitoring. The human
  table gained `BUILD` and an elided `LOG` column; full URLs stay JSON-only.
  The `ui` command and its TUI forward the reference's dir.
* **Update**: The build response schema is now decoded to match the api_3
  wire shape: `source_package` (name/version/url) carries package identity and
  the server `state` is the build rollup, with per-chroot detail fetched via
  `build-chroot/list`. The output-shape changes land in one bullet: the
  never-present `packagename`/`source_type` keys are gone, the enrichment-only
  `builds` key no longer appears in build output, and `BuildChroot` no longer
  carries a `build_id`.
* **Update**: Added the `rpm-upload` build-submit source type: `build submit
  REF --source rpm-upload --rpm PATH [--sha256 HEX]` publishes an already-built
  RPM directly into the chosen chroots, skipping the SRPM build and dist-git
  import. `--chroot` is required (an omitted list would publish to every
  project chroot) and `--sha256` verifies the file against an expected digest.
  `package create`/`package edit` reject it as a build-submit-only source. On
  instances without direct RPM upload the command fails with a
  `feature_disabled` error naming `DIRECT_RPM_UPLOAD`.
* **Update**: Verified ground-truth wire shapes for two build/package
  operations. `POST /build/create/url` returns every created build in an
  `items` envelope, so a single-URL submit is a one-item list, not a flat build
  object. `DELETE /package/delete` takes a body of
  `ownername`/`projectname`/`package_name`; the path-segment route does not
  exist upstream.
* **Update**: `--output jsonl` on a collection command streams one object per
  line instead of a single array line, so every slice-rendering command
  (submit, list) emits line-delimited JSON.
* **Creation**: Added "Submitting builds" (`docs/usage/submitting-builds.md`)
  covering the generic build options shared by every source type, chroot globs
  with `exclude_chroots`, the mutually exclusive batch options, the upload and
  `--from` caveats, the atomic batch delete, and the reproduce fallback to the
  stored source build config. Linked it from the usage index and noted the
  reproduce fallback in the debugging guide.
* **Update**: Renamed the GitHub integration guide to "Webhook integrations"
  (`docs/usage/webhook-integrations.md`) and extended it: the GitLab enable
  command and its tag-only default, the `integration disable` verify-before-
  delete flow, the `integration url --forge custom --package` form, and the
  shared secret-masking contract. The usage index link follows the rename.
  The enable wording was refined to match implementation: a hook is reused by
  its receiver prefix (forge and project id), which survives a secret
  rotation, rather than by instance.

## 2026-08-30

* **Creation**: Added the "Contributor guide" (`docs/contribution/guide.md`)
  distilling the contribution workflow and conventions from `AGENTS.md`, and
  pointed the contribution index, `docs/index.md`, and `AGENTS.md` at it.
  Removed the self-referential "Usage index" link from the usage index.
* **Creation**: Added the "Group projects" guide (`docs/usage/group-projects.md`)
  covering `@alias` namespaces: the one-time FAS and web-UI activation, group
  references in project-family commands, permissions for non-members, and the
  not-activated error hint.
* **Creation**: Added the "Instances, staging, and profiles" guide
  (`docs/usage/instances.md`) covering profile detection, authenticating to any
  instance, and using Fedora staging for testing.

## 2026-08-28

* **Update**: Corrected the NVR release steps in the release process to match
  the tag-only webhook: a branch push does not rebuild, so an NVR release
  pushes an `N-V-R` tag (`coprctl-<version>-<release>`). Verified live against
  Copr staging and against the upstream webhook source
  (`get_for_webhook_rebuild`).
* **Update**: Added a "Ground truth" section to the maintainer guide and a
  matching note in AGENTS.md, establishing the upstream Copr source
  (`github.com/fedora-copr/copr`) as the authoritative reference for the
  server, the API, and existing clients, ahead of the incomplete swagger.
* **Update**: Removed the redundant H1 title from the ADR bodies (the
  frontmatter `title` is the display name), and added ADRs 0003-0006 covering
  the anonymous-read fallback, secret-handler support, the tag-only webhook
  default, and instance detection. The ADR register now records the implemented
  decisions.

## 2026-08-27

* **Update**: Filled in the wiki pages that were placeholders, so the docs now
  reflect status quo. Added the canonical terminology and reference syntax,
  the CLI grammar, the log-streaming architecture, the agent contract (exit
  codes, error objects, event schema, MCP, skills), and a real quick start.
  Marked the decided ADR 0001 and the overview/maintainer pages stable, listed
  the full implemented package layers, and added OKF frontmatter to the
  generated command reference. The wiki is now content-complete and
  OKF-conformant with all internal links resolving.
* **Creation**: Documented the release process (normal and NVR releases, the
  Release Please PR-only and squash-merge conventions, and bump procedures for
  packaging-only changes) at `docs/contribution/release-process.md`. Linked it
  from the contribution index, maintainer guide, README, and AGENTS.md.
* **Creation**: Added ADR 0002 standardizing the project and binary name on
  `coprctl` and retiring the *Coppersmith* working name.
* **Update**: Architecture page reflects the implemented package layout.
* **Initialization**: Created the bundle root and section scaffolds
  (overview, design, architecture, adr, usage, reference, contribution).
* **Curation**: OKF conformance pass. Removed frontmatter from the design and
  architecture section index files so only the bundle root carries frontmatter.
  Added stub pages for the referenced-but-missing concepts (terminology, CLI
  grammar, log streaming, agent contract) to fix broken cross-links. Audit
