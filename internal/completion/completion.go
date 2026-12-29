// Package completion generates shell completion scripts for mobatui.
package completion

import (
	"fmt"
	"strings"

	"github.com/Eion21/mobatui/internal/i18n"
)

// Generate returns a completion script for bash, zsh, fish, or powershell.
func Generate(shell string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "bash":
		return bashScript, nil
	case "zsh":
		return zshScript, nil
	case "fish":
		return fishScript, nil
	case "powershell", "pwsh":
		return powershellScript, nil
	default:
		return "", fmt.Errorf("%s", i18n.Pickf(
			"shell no soportada %q (usa: bash, zsh, fish, powershell)",
			"unsupported shell %q (use: bash, zsh, fish, powershell)",
			shell,
		))
	}
}

const bashScript = `# mobatui bash completion
_mobatui_completions() {
  local cur prev cmd sub
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"
  local flags="--data --ugg --deadlock --lang --locale --offline --refresh --version --no-update-check --json --tui --no-color --itemset --md --out --aram --tier --vs --limit --search --help"
  local games="lol deadlock"
  local roles="top jungle mid bot support"
  local tiers="all gold+ plat+ emerald+ diamond+ master+ challenger"
  local regions="na eu asia sa oce"
  local cmds="lol deadlock compare item completion"

  if [[ "$cur" == -* ]]; then
    COMPREPLY=( $(compgen -W "$flags" -- "$cur") )
    return 0
  fi

  case "$prev" in
    --lang) COMPREPLY=( $(compgen -W "en es auto" -- "$cur") ); return 0 ;;
    --tier) COMPREPLY=( $(compgen -W "$tiers" -- "$cur") ); return 0 ;;
    --vs)
      local names
      names="$(mobatui __complete lol 2>/dev/null)"
      COMPREPLY=( $(compgen -W "$names" -- "$cur") )
      return 0
      ;;
    completion) COMPREPLY=( $(compgen -W "bash zsh fish powershell" -- "$cur") ); return 0 ;;
  esac

  cmd="${COMP_WORDS[1]}"
  if [[ $COMP_CWORD -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "$cmds" -- "$cur") )
    return 0
  fi

  case "$cmd" in
    lol)
      if [[ $COMP_CWORD -eq 2 ]]; then
        local names
        names="$(mobatui __complete lol 2>/dev/null)"
        COMPREPLY=( $(compgen -W "live $names" -- "$cur") )
      elif [[ $COMP_CWORD -eq 3 ]]; then
        COMPREPLY=( $(compgen -W "$roles vs" -- "$cur") )
      elif [[ $COMP_CWORD -ge 4 ]]; then
        local names
        names="$(mobatui __complete lol 2>/dev/null)"
        COMPREPLY=( $(compgen -W "$names $roles vs" -- "$cur") )
      fi
      ;;
    deadlock)
      sub="${COMP_WORDS[2]}"
      if [[ $COMP_CWORD -eq 2 ]]; then
        local names
        names="$(mobatui __complete deadlock 2>/dev/null)"
        COMPREPLY=( $(compgen -W "builds leaderboard player $names" -- "$cur") )
      elif [[ "$sub" == "leaderboard" || "$sub" == "lb" ]]; then
        if [[ $COMP_CWORD -eq 3 ]]; then
          COMPREPLY=( $(compgen -W "$regions" -- "$cur") )
        else
          local names
          names="$(mobatui __complete deadlock 2>/dev/null)"
          COMPREPLY=( $(compgen -W "$names" -- "$cur") )
        fi
      elif [[ "$sub" == "builds" && $COMP_CWORD -eq 3 ]]; then
        local names
        names="$(mobatui __complete deadlock 2>/dev/null)"
        COMPREPLY=( $(compgen -W "$names" -- "$cur") )
      fi
      ;;
    compare|item)
      sub="${COMP_WORDS[2]}"
      if [[ $COMP_CWORD -eq 2 ]]; then
        COMPREPLY=( $(compgen -W "$games" -- "$cur") )
      elif [[ "$cmd" == "compare" ]]; then
        local names
        names="$(mobatui __complete "$sub" 2>/dev/null)"
        COMPREPLY=( $(compgen -W "$names $roles vs" -- "$cur") )
      fi
      ;;
  esac
}
complete -F _mobatui_completions mobatui
`

const zshScript = `#compdef mobatui
# mobatui zsh completion

_mobatui() {
  local -a cmds games roles tiers regions flags shells
  cmds=(
    'lol:League of Legends builds'
    'deadlock:Deadlock builds'
    'compare:Compare two champions or heroes'
    'item:Reverse item lookup'
    'completion:Generate shell completion script'
  )
  games=('lol:League of Legends' 'deadlock:Deadlock')
  roles=('top' 'jungle' 'mid' 'bot' 'support')
  tiers=('all' 'gold+' 'plat+' 'emerald+' 'diamond+' 'master+' 'challenger')
  regions=('na' 'eu' 'asia' 'sa' 'oce')
  shells=('bash' 'zsh' 'fish' 'powershell')
  flags=(
    '--data[runtime cache directory]:dir:_files -/'
    '--ugg[u.gg data directory]:dir:_files -/'
    '--deadlock[Deadlock builds directory]:dir:_files -/'
    '--lang[UI language]:lang:(en es auto)'
    '--locale[Data Dragon locale]:locale:'
    '--offline[offline mode]'
    '--refresh[invalidate static cache]'
    '--version[print version]'
    '--no-update-check[skip update check]'
    '--json[output JSON]'
    '--tui[open interactive TUI]'
    '--no-color[disable ANSI colors]'
    '--itemset[export LoL Item Set JSON]'
    '--md[output Markdown]'
    '--out[write output to file]:file:_files'
    '--aram[use LoL ARAM mode]'
    '--tier[LoL Elo bracket]:tier:(all gold+ plat+ emerald+ diamond+ master+ challenger)'
    '--vs[LoL counter matchup enemy]:enemy:->enemy'
    '--limit[max rows for builds/leaderboard]:limit:'
    '--search[filter community builds by name]:search:'
    '--help[show help]'
  )

  _arguments -C $flags \
    '1:command:->cmd' \
    '2:arg2:->arg2' \
    '*:rest:->rest'

  case $state in
    cmd)
      _describe 'command' cmds
      ;;
    enemy)
      local -a champs
      champs=("${(@f)$(mobatui __complete lol 2>/dev/null)}")
      _describe 'enemy' champs
      ;;
    arg2)
      case $words[2] in
        completion) _describe 'shell' shells ;;
        compare|item) _describe 'game' games ;;
        lol)
          local -a champs
          champs=("${(@f)$(mobatui __complete lol 2>/dev/null)}")
          compadd live
          _describe 'character' champs
          ;;
        deadlock)
          local -a champs
          champs=("${(@f)$(mobatui __complete deadlock 2>/dev/null)}")
          compadd builds leaderboard player
          _describe 'character' champs
          ;;
      esac
      ;;
    rest)
      case $words[2] in
        lol)
          local -a champs
          champs=("${(@f)$(mobatui __complete lol 2>/dev/null)}")
          _describe 'character' champs
          _describe 'role' roles
          compadd vs
          ;;
        deadlock)
          case $words[3] in
            leaderboard|lb)
              _describe 'region' regions
              local -a champs
              champs=("${(@f)$(mobatui __complete deadlock 2>/dev/null)}")
              _describe 'character' champs
              ;;
            builds)
              local -a champs
              champs=("${(@f)$(mobatui __complete deadlock 2>/dev/null)}")
              _describe 'character' champs
              ;;
          esac
          ;;
        compare)
          local -a champs
          champs=("${(@f)$(mobatui __complete $words[3] 2>/dev/null)}")
          _describe 'character' champs
          _describe 'role' roles
          compadd vs
          ;;
      esac
      ;;
  esac
}

_mobatui "$@"
`

const fishScript = `# mobatui fish completion
complete -c mobatui -f
complete -c mobatui -n '__fish_use_subcommand' -a 'lol deadlock compare item completion'
complete -c mobatui -l data -d 'Runtime cache directory' -r
complete -c mobatui -l ugg -d 'u.gg data directory' -r
complete -c mobatui -l deadlock -d 'Deadlock builds directory' -r
complete -c mobatui -l lang -d 'UI language' -xa 'en es auto'
complete -c mobatui -l locale -d 'Data Dragon locale' -r
complete -c mobatui -l offline -d 'Offline mode'
complete -c mobatui -l refresh -d 'Invalidate static cache'
complete -c mobatui -l version -d 'Print version'
complete -c mobatui -l no-update-check -d 'Skip update check'
complete -c mobatui -l json -d 'Output JSON'
complete -c mobatui -l tui -d 'Open interactive TUI'
complete -c mobatui -l no-color -d 'Disable ANSI colors'
complete -c mobatui -l itemset -d 'Export LoL Item Set JSON'
complete -c mobatui -l md -d 'Output Markdown'
complete -c mobatui -l out -d 'Write output to file' -rF
complete -c mobatui -l aram -d 'Use LoL ARAM mode'
complete -c mobatui -l tier -d 'LoL Elo bracket' -xa 'all gold+ plat+ emerald+ diamond+ master+ challenger'
complete -c mobatui -l vs -d 'LoL counter matchup enemy' -xa '(mobatui __complete lol 2>/dev/null)'
complete -c mobatui -l limit -d 'Max rows for builds/leaderboard' -r
complete -c mobatui -l search -d 'Filter community builds by name' -r
complete -c mobatui -n '__fish_seen_subcommand_from completion' -a 'bash zsh fish powershell'
complete -c mobatui -n '__fish_seen_subcommand_from compare item' -a 'lol deadlock'
complete -c mobatui -n '__fish_seen_subcommand_from lol; and test (count (commandline -opc)) -eq 2' -a 'live (mobatui __complete lol 2>/dev/null)'
complete -c mobatui -n '__fish_seen_subcommand_from lol; and test (count (commandline -opc)) -eq 3' -a 'top jungle mid bot support vs'
complete -c mobatui -n '__fish_seen_subcommand_from lol; and test (count (commandline -opc)) -ge 4' -a '(mobatui __complete lol 2>/dev/null) top jungle mid bot support vs'
complete -c mobatui -n '__fish_seen_subcommand_from deadlock; and test (count (commandline -opc)) -eq 2' -a 'builds leaderboard player (mobatui __complete deadlock 2>/dev/null)'
complete -c mobatui -n '__fish_seen_subcommand_from leaderboard lb' -a 'na eu asia sa oce (mobatui __complete deadlock 2>/dev/null)'
complete -c mobatui -n '__fish_seen_subcommand_from builds' -a '(mobatui __complete deadlock 2>/dev/null)'
`

const powershellScript = `# mobatui PowerShell completion
Register-ArgumentCompleter -Native -CommandName mobatui -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  $tokens = $commandAst.CommandElements | ForEach-Object { $_.ToString() }
  $cmds = @('lol', 'deadlock', 'compare', 'item', 'completion')
  $games = @('lol', 'deadlock')
  $roles = @('top', 'jungle', 'mid', 'bot', 'support')
  $tiers = @('all', 'gold+', 'plat+', 'emerald+', 'diamond+', 'master+', 'challenger')
  $regions = @('na', 'eu', 'asia', 'sa', 'oce')
  $shells = @('bash', 'zsh', 'fish', 'powershell')
  $flags = @('--data', '--ugg', '--deadlock', '--lang', '--locale', '--offline', '--refresh', '--version', '--no-update-check', '--json', '--tui', '--no-color', '--itemset', '--md', '--out', '--aram', '--tier', '--vs', '--limit', '--search', '--help')

  $prev = if ($tokens.Count -ge 2) { $tokens[$tokens.Count - 2] } else { '' }
  if ($prev -eq '--tier') {
    $tiers | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
      [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
    return
  }
  if ($prev -eq '--vs') {
    (mobatui __complete lol 2>$null) | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
      [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
    return
  }

  if ($wordToComplete -like '-*') {
    $flags | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
      [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterName', $_)
    }
    return
  }

  $count = $tokens.Count
  if ($count -le 2) {
    $cmds | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
      [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
    return
  }

  $cmd = $tokens[1]
  switch ($cmd) {
    'completion' {
      $shells | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
      }
    }
    'lol' {
      if ($count -eq 3) {
        $list = @('live') + (mobatui __complete lol 2>$null)
        $list | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
          [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
      } else {
        $list = @('vs') + $roles + (mobatui __complete lol 2>$null)
        $list | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
          [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
      }
    }
    'deadlock' {
      if ($count -eq 3) {
        $list = @('builds', 'leaderboard', 'player') + (mobatui __complete deadlock 2>$null)
        $list | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
          [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
      } elseif ($tokens[2] -eq 'leaderboard' -or $tokens[2] -eq 'lb') {
        $list = $regions + (mobatui __complete deadlock 2>$null)
        $list | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
          [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
      } elseif ($tokens[2] -eq 'builds') {
        (mobatui __complete deadlock 2>$null) | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
          [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
      }
    }
    'compare' {
      if ($count -eq 3) {
        $games | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
          [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
      } else {
        $game = $tokens[2]
        $list = @('vs') + $roles + (mobatui __complete $game 2>$null)
        $list | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
          [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
      }
    }
    'item' {
      if ($count -eq 3) {
        $games | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
          [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
        }
      }
    }
  }
}
`
