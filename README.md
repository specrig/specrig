# specrig

The Claude Code plugin of [specrig](https://github.com/specrig/protocol): it
enforces Rule #11's modes for every service a `specrig.yaml` marks, whatever its
stack.

| | what |
|---|---|
| [guard](guard) | the verdict for one service from its rules, rules/1: whether the mode on allows a path, and every way to one it refuses. [protocol](protocol) runs the protocol's fixtures against it |
| [service](service) | the service of a path and the tool its marker names, its rules read once a session |
| [approval](approval) | the specification a human approved, by service and branch, kept past the session |
| [claude](claude) | the Claude Code side: the hooks, the `/specrig:` skills, and the mode a session holds |

## Install

```
/plugin marketplace add specrig/specrig
/plugin install specrig@specrig
```

For everyone on a project, in the repository root's `.claude/settings.json`:

```json
{
  "extraKnownMarketplaces": {
    "specrig": {"source": {"source": "github", "repo": "specrig/specrig"}}
  },
  "enabledPlugins": {"specrig@specrig": true}
}
```

## Modes

Every service is in redgreen until the human switches with `/specrig:spec`,
`/specrig:redgreen` or `/specrig:platform`, or with `/specrig:auto` for the whole
cycle without a stop, naming the services by path — `./services/shop`, or `./...`
for every service below a directory — and grants an area with
`/specrig:allow <area>`. One mode holds for every service the task names, and a
service it does not name is closed whole for the rest of the session, or until a
command names it. A switch names, for each service, where its `specrig/` is: the
text of the step the mode opens, which the stack's tool writes beside `specrig.md`.

`/specrig:audit` asks for an audit of the services' cases, or a review of a feature
for completeness, as each service's `specrig/audit.md` says. It changes no mode.

## The approval

The switch from spec mode to redgreen approves the specification, and the plugin keeps
what was approved: the files spec mode opens and `tests/rules.md`, with the last messages
the agent ended its turns in spec mode with. So each step can have a session of its own:

- a session that starts is told which specification waits for its approval and which was
  approved in the last two weeks, and goes on from there;
- the approval may be given in a session that starts clean: `/specrig:redgreen` there
  approves what an earlier one handed over, and the agent says which first;
- `specrig-hook changes <service>`, which the agent runs by the path a switch names,
  prints what has changed since the approval, so that a hand-over after a correction
  leads with it, and `specrig-hook handover <service>` what was handed over.

An approval is a service's on one branch, in every worktree, and follows its files to
another branch where they are as approved. It is kept for 90 days in the plugin's data on
this machine, never in the repository: a colleague approves the merge request.

## What the checks find

A switch asks the agent to end its hand-over with a line that counts what each check of the
step found: `found: questions 2, readers 0, coverage 1` in spec mode,
`found: unexpected red 0, breaks 3` in redgreen, and a task that began with a defect people
met adds `escaped 1`. A nought is a check that ran and found nothing. The plugin adds the
lines up, on this machine.

`/specrig:found` shows for each check how many hand-overs it ran in, in how many it found
something and how much, and how many defects people met first: for this repository, or for
the services named by path, and for all repositories together. It changes no mode.

A later line in the same mode corrects the earlier one, and with no mode switched on each
turn's line counts. Only the numbers are kept.

## The rules

The rules come from the tool version the service depends on: the hook asks the tool
the marker names for them once a session, and again when the marker changes, and
checks every edit against them itself.

| marker | asked |
|---|---|
| `specrig.yaml` with `guard: [dotnet, specrig]` | `dotnet specrig rules` |
| `specrig.yaml` with `guard: [npx, --no, specrig]` | `npx --no specrig rules` |
| `specrig.yaml` with `guard: [go, tool, specrig]` | `go tool specrig rules` |

A marker the tool refuses keeps every edit in the service refused, save the marker
itself in platform mode, where it is fixed. A service whose tool has no modes yet, or
does not run, stays editable, and the plugin says so once.

**No Go needed.** The hook is a Go program. Where Go is installed the plugin builds
it on first use; where it is not, it fetches the binary for the platform from the
release of the plugin's version and checks it against the release's checksums. A
hook that cannot be had lets every edit through and says so at the start of the
session.

## Development

```bash
make test
```

runs the packages, and the protocol's fixtures against the copy of the protocol in
`protocol`.

```bash
make protocol
```

refreshes that copy from a checkout of the protocol at `PROTOCOL`, `../protocol` by
default.

```bash
make release
```

builds the hook for darwin and linux, arm64 and amd64, into `dist/` with its
checksums; a tag `v<version>` matching `.claude-plugin/plugin.json` publishes them
through `.github/workflows/release.yml`.

## License

[MIT](LICENSE)
