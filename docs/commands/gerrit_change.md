## gerrit change

Find, inspect and update changes

### Examples

```
  gerrit change list --owner self
  gerrit change view 12345
  gerrit change checkout 12345
  gerrit change submit 12345
```

### Options

```
  -h, --help   help for change
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --no-pager      don't page the output
      --pager         page the output with the pager (env GERRIT_PAGER), even of a command that doesn't by default
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit](gerrit.md)	 - Work with Gerrit code review from the command line
* [gerrit change abandon](gerrit_change_abandon.md)	 - Abandon a change
* [gerrit change chain](gerrit_change_chain.md)	 - Show the changes a change is built on and the ones built beside and on it
* [gerrit change checkout](gerrit_change_checkout.md)	 - Fetch a change and switch to it in a local branch
* [gerrit change conflicts](gerrit_change_conflicts.md)	 - Check whether a change merges cleanly into its branch
* [gerrit change list](gerrit_change_list.md)	 - List changes
* [gerrit change open](gerrit_change_open.md)	 - Open a change in the web browser
* [gerrit change push](gerrit_change_push.md)	 - Push the current commit to Gerrit for review
* [gerrit change rebase](gerrit_change_rebase.md)	 - Rebase a change, or its whole chain, onto the latest commit of its branch
* [gerrit change restore](gerrit_change_restore.md)	 - Restore an abandoned change
* [gerrit change review](gerrit_change_review.md)	 - Vote on and comment on a change's current patch set
* [gerrit change reviewer](gerrit_change_reviewer.md)	 - Add or remove a change's reviewers
* [gerrit change submit](gerrit_change_submit.md)	 - Submit a change so it merges
* [gerrit change topic](gerrit_change_topic.md)	 - Set or remove a change's topic
* [gerrit change view](gerrit_change_view.md)	 - Show a change: status, votes, reviewers, files and comments

