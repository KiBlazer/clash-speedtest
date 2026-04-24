package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"clash-speedtest/internal/app"
	"clash-speedtest/internal/clash"
	"clash-speedtest/internal/config"
	"clash-speedtest/internal/output"
	"clash-speedtest/internal/score"

	"golang.org/x/term"
)

type options struct {
	configPath     string
	controller     string
	secret         string
	proxy          string
	timeout        time.Duration
	json           bool
	nonInteractive bool
}

func Run(args []string, stdin io.Reader, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		printHelp(stdout)
		return 0
	}
	ctx := context.Background()
	switch args[0] {
	case "current":
		return runCurrent(ctx, args[1:], stdout, stderr)
	case "groups":
		return runGroups(ctx, args[1:], stdout, stderr)
	case "group":
		return runGroup(ctx, args[1:], stdin, stdout, stderr)
	case "targets":
		return runTargets(args[1:], stdout, stderr)
	case "config":
		return runConfig(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		printHelp(stderr)
		return 2
	}
}

func runCurrent(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	opts, rest, err := parseFlags("current", args, stderr)
	if err != nil {
		return 2
	}
	if len(rest) != 0 {
		fmt.Fprintln(stderr, "usage: clash-speedtest current [options]")
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	results, err := app.Current(ctx, cfg, app.DefaultMeasurer(cfg.Clash.Proxy))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return writeResults(stdout, stderr, results, opts.json)
}

func runGroups(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	opts, rest, err := parseFlags("groups", args, stderr)
	if err != nil {
		return 2
	}
	if len(rest) != 0 {
		fmt.Fprintln(stderr, "usage: clash-speedtest groups [options]")
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	groups, err := app.Groups(ctx, app.NewClashClient(cfg))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for i, group := range groups {
		fmt.Fprintf(stdout, "%d\t%s\t%d nodes\tcurrent: %s\n", i+1, group.Name, len(group.Options), group.Now)
	}
	return 0
}

func runGroup(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	args = reorderGroupArgs(args)
	opts, rest, err := parseFlags("group", args, stderr)
	if err != nil {
		return 2
	}
	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	client := app.NewClashClient(cfg)
	groupName := ""
	if len(rest) > 0 {
		groupName = strings.Join(rest, " ")
	} else {
		groups, err := app.Groups(ctx, client)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if opts.nonInteractive || !isTerminal(stdin) {
			fmt.Fprintln(stderr, "group name required in non-interactive mode; run clash-speedtest groups")
			return 2
		}
		groupName, err = selectGroup(stdin, stdout, groups)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	results, warnings, err := app.Group(ctx, cfg, client, func(string) app.Measurer {
		return app.DefaultMeasurer(cfg.Clash.Proxy)
	}, groupName, 800*time.Millisecond)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	return writeResults(stdout, stderr, results, opts.json)
}

func reorderGroupArgs(args []string) []string {
	valueFlags := map[string]bool{
		"--config":     true,
		"--controller": true,
		"--secret":     true,
		"--proxy":      true,
		"--timeout":    true,
	}
	boolFlags := map[string]bool{
		"--json":            true,
		"--non-interactive": true,
	}
	var flags []string
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--") {
			name := arg
			if eq := strings.Index(arg, "="); eq >= 0 {
				name = arg[:eq]
			}
			switch {
			case valueFlags[name]:
				flags = append(flags, arg)
				if !strings.Contains(arg, "=") && i+1 < len(args) {
					flags = append(flags, args[i+1])
					i++
				}
			case boolFlags[name]:
				flags = append(flags, arg)
			default:
				positional = append(positional, arg)
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}

func runTargets(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "list" {
		fmt.Fprintln(stderr, "usage: clash-speedtest targets list")
		return 2
	}
	for _, target := range config.Default().Targets {
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", target.Name, target.Kind, target.URL)
	}
	return 0
}

func runConfig(args []string, stdout, stderr io.Writer) int {
	opts, rest, err := parseFlags("config", args, stderr)
	if err != nil {
		return 2
	}
	if len(rest) != 1 {
		fmt.Fprintln(stderr, "usage: clash-speedtest config <path|init> [--config path]")
		return 2
	}
	path := opts.configPath
	if path == "" {
		path = config.DefaultPath()
	}
	switch rest[0] {
	case "path":
		fmt.Fprintln(stdout, path)
		return 0
	case "init":
		if err := config.WriteDefault(path); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, path)
		return 0
	default:
		fmt.Fprintln(stderr, "usage: clash-speedtest config <path|init> [--config path]")
		return 2
	}
}

func parseFlags(name string, args []string, stderr io.Writer) (options, []string, error) {
	var opts options
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.configPath, "config", "", "config file path")
	fs.StringVar(&opts.controller, "controller", "", "Clash controller URL")
	fs.StringVar(&opts.secret, "secret", "", "Clash controller secret")
	fs.StringVar(&opts.proxy, "proxy", "", "local proxy URL")
	fs.DurationVar(&opts.timeout, "timeout", 0, "command timeout")
	fs.BoolVar(&opts.json, "json", false, "write JSON output")
	fs.BoolVar(&opts.nonInteractive, "non-interactive", false, "disable prompts")
	if err := fs.Parse(args); err != nil {
		return options{}, nil, err
	}
	return opts, fs.Args(), nil
}

func loadConfig(opts options) (config.Config, error) {
	cfg, err := config.Load(opts.configPath)
	if err != nil {
		return config.Config{}, err
	}
	if opts.controller != "" {
		cfg.Clash.Controller = opts.controller
	}
	if opts.secret != "" {
		cfg.Clash.Secret = opts.secret
	}
	if opts.proxy != "" {
		cfg.Clash.Proxy = opts.proxy
	}
	return cfg, cfg.Validate()
}

func writeResults(stdout, stderr io.Writer, results []score.NodeResult, jsonOut bool) int {
	var err error
	if jsonOut {
		err = output.WriteJSON(stdout, results)
	} else {
		err = output.WriteTable(stdout, results)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func selectGroup(stdin io.Reader, stdout io.Writer, groups []clash.Group) (string, error) {
	if len(groups) == 0 {
		return "", fmt.Errorf("no selectable proxy groups found")
	}
	fmt.Fprintln(stdout, "Available proxy groups:")
	fmt.Fprintln(stdout)
	for i, group := range groups {
		fmt.Fprintf(stdout, "  %d. %s\t%d nodes, current: %s\n", i+1, group.Name, len(group.Options), group.Now)
	}
	fmt.Fprintf(stdout, "\nSelect group [1-%d]: ", len(groups))
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		return "", err
	}
	choice, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || choice < 1 || choice > len(groups) {
		return "", fmt.Errorf("invalid group selection")
	}
	return groups[choice-1].Name, nil
}

func isTerminal(r io.Reader) bool {
	if f, ok := r.(*os.File); ok {
		return term.IsTerminal(int(f.Fd()))
	}
	return false
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: clash-speedtest <command> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  current       Measure the currently selected node")
	fmt.Fprintln(w, "  group         Measure nodes in a Clash proxy group")
	fmt.Fprintln(w, "  groups        List selectable Clash proxy groups")
	fmt.Fprintln(w, "  targets list  List built-in measurement targets")
	fmt.Fprintln(w, "  config path   Print the active config path")
	fmt.Fprintln(w, "  config init   Create the default TOML config")
}
