package main

import (
	"fmt"
	"strconv"
	"strings"
)

// parseOptions parses flags in any position, allowing values as "--flag value"
// or "--flag=value". valueAliases and boolAliases map every accepted spelling
// to a canonical name.
func parseOptions(args []string, valueAliases, boolAliases map[string]string) (values map[string]string, flags map[string]bool, provided map[string]bool, positionals []string, err error) {
	values = map[string]string{}
	flags = map[string]bool{}
	provided = map[string]bool{}
	afterDoubleDash := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if afterDoubleDash {
			positionals = append(positionals, arg)
			continue
		}
		if arg == "--" {
			afterDoubleDash = true
			continue
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positionals = append(positionals, arg)
			continue
		}

		name, value, hasValue := strings.Cut(arg, "=")
		if canonical, ok := boolAliases[name]; ok {
			if hasValue {
				parsed, parseErr := strconv.ParseBool(value)
				if parseErr != nil {
					return nil, nil, nil, nil, fmt.Errorf("option %s: invalid boolean %q", name, value)
				}
				flags[canonical] = parsed
			} else {
				flags[canonical] = true
			}
			provided[canonical] = true
			continue
		}
		if canonical, ok := valueAliases[name]; ok {
			if !hasValue {
				i++
				if i >= len(args) {
					return nil, nil, nil, nil, fmt.Errorf("option %s requires a value", name)
				}
				value = args[i]
			}
			values[canonical] = value
			provided[canonical] = true
			continue
		}
		return nil, nil, nil, nil, fmt.Errorf("unknown option %q", name)
	}
	return values, flags, provided, positionals, nil
}

func parsePort(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("port must not be empty")
	}
	port, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid port %q", raw)
	}
	if port < 1 || port > 65535 {
		return 0, fmt.Errorf("port must be between 1 and 65535")
	}
	return port, nil
}

func parseTags(raw string) []string {
	parts := strings.Split(raw, ",")
	return mergeTags(nil, parts)
}

func mergeTags(existing, add []string) []string {
	out := make([]string, 0, len(existing)+len(add))
	seen := map[string]bool{}
	appendTag := func(tag string) {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			return
		}
		key := strings.ToLower(tag)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, tag)
	}
	for _, tag := range existing {
		appendTag(tag)
	}
	for _, tag := range add {
		appendTag(tag)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseTarget(target, userFlag string) (username, host string, err error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", "", fmt.Errorf("missing host")
	}
	username = ""
	host = target
	if at := strings.LastIndex(target, "@"); at >= 0 {
		username = target[:at]
		host = target[at+1:]
	}
	if strings.TrimSpace(userFlag) != "" {
		username = userFlag
	}
	username = strings.TrimSpace(username)
	host = strings.TrimSpace(host)
	if host == "" {
		return "", "", fmt.Errorf("missing host")
	}
	if strings.ContainsAny(host, " \t\r\n") {
		return "", "", fmt.Errorf("host must not contain whitespace")
	}
	if strings.ContainsAny(username, " \t\r\n") {
		return "", "", fmt.Errorf("username must not contain whitespace")
	}
	return username, host, nil
}
