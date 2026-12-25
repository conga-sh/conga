# 22 — App deprecation

Whole-command deprecation: `app.Deprecated("...")` prints a warning when the
root or a subcommand runs, and a banner above every help screen, while the
commands keep working normally.

## Run it

```sh
go run ./_examples/22-app-deprecation
go run ./_examples/22-app-deprecation deploy -f
go run ./_examples/22-app-deprecation --help
```

## What to look for

- The warning and the banner name the replacement guidance.
- Deprecation does not change exit codes or command behavior.

## Test

```sh
go test ./_examples/22-app-deprecation
```

Related: [23 — Member deprecation](../23-member-deprecation/),
[Reference: builtins & deprecation](https://docs.conga.sh/reference/builtins/).
