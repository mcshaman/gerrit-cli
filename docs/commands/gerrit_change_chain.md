## gerrit change chain

Show the changes a change is built on and the ones built beside and on it

### Synopsis

Draws the relation chain a change belongs to as a graph, newest first, down to
its branch: the changes it is built on (marked ○, the change itself ●), and every
open change built on it or on one of the open changes below it, or on an older
patch set of the merged change at the bottom, each branch in a column of its own.
Each change shows its number and subject, then what the web UI's Relation chain
says about it, in its colours, and its owner, then its topic, if it has one, and
when it was created and last updated, which includes comments and votes:

  Not current         the chain is built on a patch set the change has replaced
                      (also "Merged, not current" and "Abandoned, not current")
  Indirect relation   built on a patch set the chain isn't made of, such as an
                      older one of the change below it
  Merge Conflict      it can't be merged into its branch until it's rebased; shown
                      before the state, and in place of Active
  Merged, Abandoned, WIP, Submittable (also marked ✓) or Active

Merge Conflict needs the server to support the is:mergeable search, or an HTTP
access token (see `gerrit --help`): with one, it asks Gerrit's REST API about
each open change in the chain. If the token is set but the REST API can't be
reached with it, it stops with the error.

On a terminal it opens an interactive view with the cursor on the change: up and
down move between the changes, Enter checks out the latest patch set of the one
the cursor is on, as `gerrit change checkout` does, and q quits.

--owner leaves out the side branches with none of the account's changes, and
greys out the others' changes in the line, which stays whole down to the branch.

Without a change, it uses the one HEAD belongs to (the Change-Id in its commit
message). With --json, "rebase" lists the changes to rebase, in order, to bring
the chain up to date.

```
gerrit change chain [<number|Change-Id>] [flags]
```

### Examples

```
  gerrit change chain
  gerrit change chain 12345
  gerrit change chain 12345 --owner self
  gerrit change chain 12345 --no-interactive
  gerrit change chain 12345 --json
```

### Options

```
  -h, --help             help for chain
  -i, --interactive      open the interactive view on a terminal, whatever the settings say (env GERRIT_INTERACTIVE)
      --json             print JSON
  -I, --no-interactive   print the output instead of opening the interactive view
  -o, --owner string     only side branches with changes owned by this account ("self" for you)
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit change](gerrit_change.md)	 - Find, inspect and update changes

