# Agent instructions

## When a change is done

Before saying a change is done:

1. Run `make lint` and `make test`; fix every issue.
2. Review your own diff (in Claude Code: `/code-review`), fix the
   findings, and run step 1 again.
3. Report what was checked and what was not (for example, not tried
   against the real API).

## Notes

- After changing the MCP tools, run `make install`. With the server
  registered as `asc mcp --dev` (see README), no reconnect is needed,
  except after changing `internal/devproxy`.
