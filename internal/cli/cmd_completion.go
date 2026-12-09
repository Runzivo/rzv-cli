package cli

import (
	"fmt"
	"sort"
	"strings"
)

const completionUsage = `Usage:
  rzv completion <bash|zsh|fish|powershell>

Generate shell completion scripts for rzv.
`

func init() {
	register("completion", "Generate shell completion scripts (bash, zsh, fish, powershell)", runCompletion)
	commandUsage["completion"] = completionUsage
}

func runCompletion(a *app, cmd *command) error {
	if err := cmd.allow(); err != nil {
		return err
	}
	if err := cmd.expectArgs(1, "rzv completion <bash|zsh|fish|powershell>"); err != nil {
		return err
	}
	names := make([]string, 0, len(commands))
	for k := range commands {
		names = append(names, k)
	}
	sort.Strings(names)
	joined := strings.Join(names, " ")

	switch strings.ToLower(cmd.args[0]) {
	case "bash":
		fmt.Fprintf(a.Stdout, `_rzv_completions() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  if [[ ${COMP_CWORD} -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "%s" -- "${cur}") )
    return 0
  fi
}
complete -F _rzv_completions rzv
`, joined)
	case "zsh":
		fmt.Fprintf(a.Stdout, `#compdef rzv
_rzv() {
  local -a commands
  commands=(%s)
  _describe 'command' commands
}
_rzv "$@"
`, joined)
	case "fish":
		for _, n := range names {
			fmt.Fprintf(a.Stdout, "complete -c rzv -f -n '__fish_use_subcommand' -a '%s'\n", n)
		}
	case "powershell":
		fmt.Fprintf(a.Stdout, `Register-ArgumentCompleter -Native -CommandName rzv -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  @(%s) | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
    [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
  }
}
`, "'"+strings.Join(names, "', '")+"'")
	default:
		return usageError("Unsupported shell %q. Supported: bash, zsh, fish, powershell.", cmd.args[0])
	}
	return nil
}
