package cli

import (
	"fmt"
	"os"
	"strings"
)

func parseFlags(args []string, envNamePrefix string, flags *FlagSet) ([]string, error) {
	// env vars
	if envNamePrefix != "" {
		for _, s := range os.Environ() {
			kv := strings.SplitN(s, "=", 2)
			key := strings.ToUpper(kv[0])
			if strings.HasPrefix(key, envNamePrefix) {
				key = strings.Replace(key, envNamePrefix, "", 1)
				name := strings.ReplaceAll(strings.ToLower(key), "_", "-")
				if err := flags.setValue(name, kv[0], []string{kv[1]}, SourceEnv); err != nil {
					return nil, fmt.Errorf("unknown environment variable '%s' (value '%s')", kv[0], kv[1])
				}
			}
		}
	}

	// CLI args
	inPositionalArgs := false
	var positionalArgs []string
	for i := 0; i < len(args); i++ {
		s := args[i]
		if len(s) < 2 || s[0] != '-' {
			positionalArgs = append(positionalArgs, s)
			continue
		} else if inPositionalArgs {
			// currently, no positional argument with prefix -- are defined
			return nil, fmt.Errorf("unknown positional argument: '%s'", s)
		}

		index := 1

		if s[1] == '-' {
			index++
			if len(s) == 2 {
				inPositionalArgs = true
				continue
			}
		}

		name := s[index:]
		value := ""
		hasValue := false

		if len(name) == 0 || name[0] == '-' || name[0] == '=' {
			return nil, fmt.Errorf("invalid argument %v", s)
		}

		// search for =
		for i := 1; i < len(name); i++ { // = can not be first
			if name[i] == '=' {
				value = name[i+1:]
				name = name[0:i]
				hasValue = true
				break
			}
		}

		typed := s[:index] + name
		param := strings.ToLower(name)
		if hasValue {
			if strings.HasPrefix(param, "no-") {
				param, value = normalizeNoFlags(param, value)
			}

			if err := flags.setValue(param, typed, []string{value}, SourceCli); err != nil {
				return nil, err
			}
			continue
		}

		// value is next args
		values := takeValues(flags.flagType(strings.TrimPrefix(param, "no-")), args[i+1:])
		i += len(values)

		if len(values) == 0 {
			values = []string{""}
		}

		if strings.HasPrefix(param, "no-") {
			param, value = normalizeNoFlags(param, values[0])
			values = []string{value}
		}

		if err := flags.setValue(param, typed, values, SourceCli); err != nil {
			return nil, err
		}
	}

	return positionalArgs, nil
}

// takeValues returns the arguments after a flag that belong to it. Only list flags are
// greedy; all other flags take at most one value, so remaining arguments stay positional.
func takeValues(flagType string, rest []string) []string {
	switch flagType {
	case "list":
		n := 0
		for n < len(rest) && !strings.HasPrefix(rest[n], "-") {
			n++
		}
		return rest[:n]
	case "bool":
		// a bool flag without value is true, so only an explicit bool belongs to it
		if len(rest) > 0 && (rest[0] == "true" || rest[0] == "false") {
			return rest[:1]
		}
		return nil
	default:
		if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			return rest[:1]
		}
		return nil
	}
}

func normalizeNoFlags(param, value string) (string, string) {
	param = strings.TrimPrefix(param, "no-")
	if value != "" {
		if value == "true" {
			value = "false"
		} else {
			value = "true"
		}
	} else {
		value = "false"
	}
	return param, value
}
