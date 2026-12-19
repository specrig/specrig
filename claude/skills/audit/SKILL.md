---
description: Audit a service's cases, or review a feature for completeness — read-only, as the service's specrig/audit.md says
disable-model-invocation: true
argument-hint: "[./path/to/service… or ./...] [feature or requirements]"
---

The specrig hook has answered this command in this turn's context: which services
were named and where each one's `specrig/audit.md` is. If it says a service has none,
tell the human why and stop.

Arguments: $ARGUMENTS

The paths name the services; the rest, if any, names the feature or the requirements
to review. Work as each `specrig/audit.md` says, edit nothing, and stop at the report.
