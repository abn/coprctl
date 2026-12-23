---
name: coprctl
description: >-
  Use for any Fedora Copr task, before copr-cli or curl against the Copr API,
  including when Copr is one step of a release: check, list, wait for, submit,
  rebuild, or cancel builds; per-chroot results and build logs; projects,
  packages, chroots, permissions, and webhooks.
---

# coprctl

`coprctl` replaces `copr-cli` and direct calls to `/api_3`. Commands are
`coprctl RESOURCE VERB REF`. A `REF` is `owner/project`, `@group/project`,
`owner/project/package`, a build id, or the URL of a Copr page.

## Recipes

Check a build, with every chroot:

```bash
coprctl status BUILD_ID
```

Wait for a build. This blocks until it finishes, so do not write a polling loop:

```bash
coprctl build watch BUILD_ID --timeout 1h
```

Wait for the build that a push or tag triggers. Note the newest id **before**
pushing, or an older build can pass for the new one:

```bash
coprctl build list OWNER/PROJECT --limit 1 --fields id
git push --follow-tags
coprctl build watch OWNER/PROJECT --after ID --timeout 1h
```

Find out why a build failed (the `coprctl-debug` skill has the full workflow):

```bash
coprctl log failures BUILD_ID
```

Rebuild a package, or only the chroots that failed:

```bash
coprctl build rebuild OWNER/PROJECT/PACKAGE
coprctl build rebuild OWNER/PROJECT/PACKAGE --only-failed BUILD_ID
```

Submit a local spec or an SRPM and wait for the result:

```bash
coprctl build submit OWNER/PROJECT --from ./rpm --watch
coprctl build submit OWNER/PROJECT --source upload --upload ./foo.src.rpm --watch
```

See the state of a project:

```bash
coprctl status OWNER/PROJECT
coprctl monitor OWNER/PROJECT
coprctl build list OWNER/PROJECT --limit 5 --fields id,state
```

Create a project that builds on every tag:

```bash
coprctl project create OWNER/PROJECT --chroot fedora-rawhide-x86_64
coprctl package create OWNER/PROJECT/PACKAGE --source scm --clone-url URL --spec NAME.spec
coprctl integration github enable OWNER/PROJECT --repo OWNER/REPO
```

## Reading results

- Output is JSON when stdout is not a terminal. `--fields id,state` keeps only
  those top-level fields, and `--output plain` prints a compact table.
- Trust the exit code: 0 success, 2 usage, 4 a build failed or was canceled,
  7 authentication, 8 not found, 11 timeout, 12 drift.
- Errors are JSON on stderr. Follow the `hint`, and retry only when `retryable`
  is true.
- Reading needs no credentials. When a write fails, run `coprctl doctor`.

## Delegating

A subagent may not load this skill, and will reach for `copr-cli` if the brief
mentions it. Name `coprctl` and the exact command in the brief, for example:
"wait with `coprctl build watch OWNER/PROJECT --after ID`".

## Coming from copr-cli

`copr-cli` verbs that only read also work as `coprctl` verbs. For any other,
print the equivalent:

```bash
coprctl compat copr-cli build-package OWNER/PROJECT --name PACKAGE
```

## Commands

Run any of them with `--help` for its flags.

- `coprctl auth`: login, rotate, status
- `coprctl build`: cancel, delete, download, get, list, rebuild, reproduce, srpm, submit, watch
- `coprctl cache`: clear
- `coprctl chroot`: list
- `coprctl completion`: bash, fish, powershell, zsh
- `coprctl config`: import, migrate, set, show
- `coprctl integration`: disable, rotate-secret, trigger, url
- `coprctl integration github`: enable
- `coprctl integration gitlab`: enable
- `coprctl log`: detective, failures, tail
- `coprctl mcp`: serve
- `coprctl package`: create, delete, edit, get, list, reset
- `coprctl project chroot`: disable, enable, get, list
- `coprctl project`: create, delete, edit, fork, get, list, regenerate-repos, search
- `coprctl project permission`: can-build-in, list, request, set
- `coprctl rpm`: list-files
- `coprctl skill`: install, list, print
- `coprctl`: apply, compat, detect, diff, doctor, export, init, monitor, schema, status, sync, try, ui, validate, version
