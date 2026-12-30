## gerrit change list

List changes

### Synopsis

Lists changes, newest first. Inside a git repository cloned from the configured
Gerrit server, only changes for that project, and for the branch the current
branch tracks, are listed unless --project, --branch, --all-projects or
--all-branches says otherwise.

Any of Gerrit's search operators works as an argument too (see "Searching
Changes" in Gerrit's documentation), and Tab completes them and their values.
An operator takes the place of what a flag would have defaulted to:
status: or is:merged instead of open changes, project: or branch: instead of
the current repository's, limit: instead of 25. Negate one with a leading -,
e.g. -is:wip.

Each change is shown with its subject, then its details in the order of the web
UI's change list. The owner and reviewers have their Code-Review vote next to
their name, as in `gerrit change view`; the size is the web UI's (XS to XL) with
the lines added and removed; the status is Merged, Abandoned, WIP, Ready or Not
ready. Last come the votes on the current patch set, positive in green and
negative in red, under whichever labels the server has, Code-Review first.

With an HTTP access token (see `gerrit --help`), it reads Gerrit's REST API too
and lists every submit requirement, with or without votes, with a green tick when
it's satisfied or a grey cross when it isn't. If the token is set but the REST API
can't be reached with it, it stops with the error.

--json is the format for scripts; it doesn't use the token. Set NO_COLOR to turn
colour off.

```
gerrit change list [search operators...] [flags]
```

### Examples

```
  gerrit change list --owner self
  gerrit change list --reviewer self --all-projects
  gerrit change list --status merged --limit 10
  gerrit change list is:wip label:Verified=-1
  gerrit change list -A owner:alice -is:wip
  gerrit change list project:tools/cli status:merged
```

### Options

```
      --all-branches      don't limit the list to the branch the current branch tracks
  -A, --all-projects      don't limit the list to the current repository's project
  -b, --branch string     only changes targeting this branch
  -h, --help              help for list
  -i, --interactive       open the interactive view on a terminal, whatever the settings say (env GERRIT_INTERACTIVE)
      --json              print JSON
  -n, --limit int         list at most this many changes (0 for the server's limit) (default 25)
  -I, --no-interactive    print the output instead of opening the interactive view
  -o, --owner string      only changes owned by this account ("self" for you)
  -p, --project string    only changes in this project
  -r, --reviewer string   only changes this account reviews ("self" for you)
  -s, --status string     open, merged, abandoned, closed or all (default "open")
  -t, --topic string      only changes with this topic
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit change](gerrit_change.md)	 - Find, inspect and update changes

