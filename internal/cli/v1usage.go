package cli

import (
	"strconv"
	"strings"
)

// v1CommandGuidance covers the commands registered in v1 that have no v2
// command of the same name. It is used only after v2 dispatch has failed.
func v1CommandGuidance(name string) string {
	switch name {
	case "attest":
		return "nothing replaces it: reviews and verdicts are recorded on stories (machinery review, machinery accept)"
	case "baseline":
		return "machinery arch --write-baseline or machinery tests --write-baseline"
	case "oracle":
		return "machinery gen writes the transition cases"
	case "verify-checkers":
		return "machinery checkers run"
	case "verify-formal":
		return "machinery formal check (docs/formats.md section 16.9)"
	case "alloy", "compose", "doctor", "embed", "hook-state", "install", "ir-dump", "pack", "packet",
		"preflight", "project", "recover", "refine", "scale", "sweep", "tla", "tokens-equal", "uninstall",
		"update", "verify-c4":
		return "nothing replaces it"
	default:
		return ""
	}
}

// isV1Check recognizes the one positional design directory and v1 flags.
// It inspects arguments only; v1 check accepted flags on either side of the directory.
func isV1Check(args []string) bool {
	positionals := 0
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			return positionals+len(args) == 1
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positionals++
			continue
		}
		name, value, joined := strings.Cut(arg, "=")
		switch name {
		case "--impl", "--gate", "--commit":
			if !joined {
				if len(args) == 0 {
					return false
				}
				args = args[1:]
			}
		case "--complete", "--explain", "--landing", "--verbose", "--warnings-as-errors":
			if joined {
				if _, err := strconv.ParseBool(value); err != nil {
					return false
				}
			}
		default:
			return false
		}
	}
	return positionals == 1
}
