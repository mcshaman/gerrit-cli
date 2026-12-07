## gerrit completion

Print the shell completion script

### Synopsis

Prints a script that makes your shell complete gerrit's commands, flags, projects,
branches, groups, people and change numbers.

bash (needs the bash-completion package):
  mkdir -p ~/.local/share/bash-completion/completions
  gerrit completion bash > ~/.local/share/bash-completion/completions/gerrit

zsh (add to the end of ~/.zshrc, so it comes after compinit or oh-my-zsh):
  echo 'source <(gerrit completion zsh)' >> ~/.zshrc

fish:
  gerrit completion fish > ~/.config/fish/completions/gerrit.fish

Then open a new shell. Values come from a cache that `gerrit cache refresh` fills;
the first completion of each kind fetches it if needed.

```
gerrit completion bash|zsh|fish
```

### Examples

```
  gerrit completion bash > ~/.local/share/bash-completion/completions/gerrit
  source <(gerrit completion zsh)
  gerrit completion fish > ~/.config/fish/completions/gerrit.fish
```

### Options

```
  -h, --help   help for completion
```

### Options inherited from parent commands

```
      --host string   Gerrit SSH host or ~/.ssh/config alias (env GERRIT_HOST)
      --port int      Gerrit SSH port; 0 leaves it to your ssh config (env GERRIT_PORT) (default 29418)
      --user string   Gerrit user name; empty leaves it to your ssh config (env GERRIT_USER)
```

### SEE ALSO

* [gerrit](gerrit.md)	 - Work with Gerrit code review from the command line

