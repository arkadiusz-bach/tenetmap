package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// A small argument parser with the behaviour of the argparse setup the Python version had: subcommands,
// --name value and --name=value, unique prefixes of long options, -h, and errors with exit code 2.

type option struct {
	name     string // --project
	short    string // -o
	dest     string
	flag     bool
	required bool
	def      string
	metavar  string
	help     string
	many     bool // a positional argument that takes any number of values, joined with commas, and may be left out
}

type command struct {
	name       string
	help       string
	options    []*option
	positional *option
	second     *option // a second positional argument after positional, e.g. the text of tenetmap task comment ID TEXT
	hidden     bool    // left out of the list of commands, e.g. "task list", which the list shows as task
}

type args struct {
	command string
	values  map[string]string
	flags   map[string]bool
}

func (a *args) get(dest string) string { return a.values[dest] }

func (a *args) has(dest string) bool { _, ok := a.values[dest]; return ok }

func (o *option) meta() string {
	if o.metavar != "" {
		return o.metavar
	}
	return strings.ToUpper(o.dest)
}

func (c *command) usage() string {
	var opts []string
	opts = append(opts, "[-h]")
	for _, o := range c.options {
		s := o.name
		if !o.flag {
			s += " " + o.meta()
		}
		if !o.required {
			s = "[" + s + "]"
		}
		opts = append(opts, s)
	}
	var pos []string
	if c.positional != nil {
		if c.positional.many {
			pos = append(pos, "["+c.positional.dest+" ...]")
		} else {
			pos = append(pos, c.positional.dest)
		}
	}
	if c.second != nil {
		pos = append(pos, "["+c.second.dest+"]")
	}
	return wrapUsage("tenetmap "+c.name, opts, pos)
}

// wrapUsage lays out a usage line as argparse does at the width of the terminal (COLUMNS, or 80).
func wrapUsage(prog string, opts, pos []string) string {
	const prefix = "usage: "
	width := terminalWidth() - 2
	all := append(append([]string{prog}, opts...), pos...)
	usage := strings.Join(all, " ")
	if len(prefix)+len(usage) <= width {
		return prefix + usage
	}
	getLines := func(parts []string, indent string, withPrefix bool) []string {
		var lines, line []string
		lineLen := len(indent) - 1
		if withPrefix {
			lineLen = len(prefix) - 1
		}
		for _, part := range parts {
			if lineLen+1+len(part) > width && len(line) > 0 {
				lines = append(lines, indent+strings.Join(line, " "))
				line = nil
				lineLen = len(indent) - 1
			}
			line = append(line, part)
			lineLen += len(part) + 1
		}
		if len(line) > 0 {
			lines = append(lines, indent+strings.Join(line, " "))
		}
		if withPrefix {
			lines[0] = lines[0][len(indent):]
		}
		return lines
	}
	var lines []string
	if float64(len(prefix)+len(prog)) <= 0.75*float64(width) {
		indent := strings.Repeat(" ", len(prefix)+len(prog)+1)
		if len(opts) > 0 {
			lines = getLines(append([]string{prog}, opts...), indent, true)
			if len(pos) > 0 {
				lines = append(lines, getLines(pos, indent, false)...)
			}
		} else {
			lines = getLines(append([]string{prog}, pos...), indent, true)
		}
	} else {
		indent := strings.Repeat(" ", len(prefix))
		lines = []string{prog}
		lines = append(lines, getLines(opts, indent, false)...)
		lines = append(lines, getLines(pos, indent, false)...)
	}
	return prefix + strings.Join(lines, "\n")
}

func terminalWidth() int {
	if v, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && v > 0 {
		return v
	}
	if w := stdoutColumns(); w > 0 {
		return w
	}
	return 80
}

func mainUsage(commands []*command) string {
	var names []string
	for _, c := range commands {
		if !c.hidden {
			names = append(names, c.name)
		}
	}
	return "usage: tenetmap [-h] {" + strings.Join(names, ",") + "} ..."
}

func argError(usage, prog, message string) {
	fmt.Fprintln(os.Stderr, usage)
	fmt.Fprintf(os.Stderr, "%s: error: %s\n", prog, message)
	os.Exit(2)
}

func (c *command) printHelp() {
	fmt.Println(c.usage())
	fmt.Println()
	if c.positional != nil {
		fmt.Println("positional arguments:")
		fmt.Printf("  %-22s %s\n", c.positional.dest, c.positional.help)
		if c.second != nil {
			fmt.Printf("  %-22s %s\n", c.second.dest, c.second.help)
		}
		fmt.Println()
	}
	fmt.Println("options:")
	fmt.Printf("  %-22s %s\n", "-h, --help", "show this help message and exit")
	for _, o := range c.options {
		left := o.name
		if o.short != "" {
			left = o.short + " " + o.meta() + ", " + o.name + " " + o.meta()
		} else if !o.flag {
			left += " " + o.meta()
		}
		help := strings.ReplaceAll(o.help, "%(default)s", o.def)
		if len(left) > 22 {
			fmt.Printf("  %s\n  %-22s %s\n", left, "", help)
		} else {
			fmt.Printf("  %-22s %s\n", left, help)
		}
	}
}

func parseArgs(commands []*command, argv []string, description string) *args {
	if len(argv) == 0 {
		argError(mainUsage(commands), "tenetmap", "the following arguments are required: command")
	}
	first := argv[0]
	if first == "-h" || first == "--help" {
		fmt.Println(mainUsage(commands))
		fmt.Println()
		fmt.Println(description)
		fmt.Println()
		fmt.Println("positional arguments:")
		for _, c := range commands {
			if !c.hidden {
				fmt.Printf("    %-12s %s\n", c.name, c.help)
			}
		}
		fmt.Println()
		fmt.Println("options:")
		fmt.Println("  -h, --help  show this help message and exit")
		os.Exit(0)
	}
	var cmd *command
	for _, c := range commands {
		if c.name == first {
			cmd = c
		}
	}
	if cmd == nil {
		if strings.HasPrefix(first, "-") {
			argError(mainUsage(commands), "tenetmap", "the following arguments are required: command")
		}
		var names []string
		for _, c := range commands {
			if !c.hidden {
				names = append(names, c.name) // as argparse of Python 3.12.8 and later writes them, without quotes
			}
		}
		argError(mainUsage(commands), "tenetmap",
			fmt.Sprintf("argument command: invalid choice: '%s' (choose from %s)", first, strings.Join(names, ", ")))
	}
	prog := "tenetmap " + cmd.name
	result := &args{command: cmd.name, values: map[string]string{}, flags: map[string]bool{}}
	var extra []string
	rest := argv[1:]
	onlyPositional := false
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if onlyPositional || !strings.HasPrefix(arg, "-") || arg == "-" {
			if cmd.positional != nil && cmd.positional.many {
				if result.has(cmd.positional.dest) {
					arg = result.values[cmd.positional.dest] + "," + arg
				}
				result.values[cmd.positional.dest] = arg
			} else if cmd.positional != nil && !result.has(cmd.positional.dest) {
				result.values[cmd.positional.dest] = arg
			} else if cmd.second != nil && !result.has(cmd.second.dest) {
				result.values[cmd.second.dest] = arg
			} else {
				extra = append(extra, arg)
			}
			continue
		}
		if arg == "--" {
			onlyPositional = true
			continue
		}
		if arg == "-h" || arg == "--help" {
			cmd.printHelp()
			os.Exit(0)
		}
		name, value, hasValue := arg, "", false
		if j := strings.Index(arg, "="); j >= 0 && strings.HasPrefix(arg, "--") {
			name, value, hasValue = arg[:j], arg[j+1:], true
		}
		var opt *option
		if strings.HasPrefix(name, "--") {
			var matches []*option
			for _, o := range cmd.options {
				if o.name == name {
					matches = []*option{o}
					break
				}
				if strings.HasPrefix(o.name, name) {
					matches = append(matches, o)
				}
			}
			if strings.HasPrefix("--help", name) && len(name) > 2 {
				if len(matches) == 0 {
					cmd.printHelp()
					os.Exit(0)
				}
			}
			if len(matches) > 1 {
				names := make([]string, len(matches))
				for k, m := range matches {
					names[k] = m.name
				}
				if strings.HasPrefix("--help", name) {
					names = append([]string{"--help"}, names...)
				}
				argError(cmd.usage(), prog, fmt.Sprintf("ambiguous option: %s could match %s", name, strings.Join(names, ", ")))
			}
			if len(matches) == 1 {
				opt = matches[0]
			}
		} else {
			for _, o := range cmd.options {
				if o.short != "" && strings.HasPrefix(arg, o.short) {
					opt = o
					if len(arg) > len(o.short) {
						value, hasValue = strings.TrimPrefix(arg[len(o.short):], "="), true
					}
				}
			}
		}
		if opt == nil {
			extra = append(extra, arg)
			continue
		}
		label := opt.name
		if opt.short != "" {
			label = opt.short + "/" + opt.name
		}
		if opt.flag {
			if hasValue {
				argError(cmd.usage(), prog, fmt.Sprintf("argument %s: ignored explicit argument '%s'", label, value))
			}
			result.flags[opt.dest] = true
			continue
		}
		if !hasValue {
			if i+1 >= len(rest) || (strings.HasPrefix(rest[i+1], "-") && rest[i+1] != "-") {
				argError(cmd.usage(), prog, fmt.Sprintf("argument %s: expected one argument", label))
			}
			i++
			value = rest[i]
		}
		result.values[opt.dest] = value
	}
	var missing []string
	for _, o := range cmd.options {
		if o.required && !result.has(o.dest) {
			missing = append(missing, o.name)
		}
	}
	if cmd.positional != nil && !cmd.positional.many && !result.has(cmd.positional.dest) {
		missing = append(missing, cmd.positional.dest)
	}
	if len(missing) > 0 {
		argError(cmd.usage(), prog, "the following arguments are required: "+strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		argError(mainUsage(commands), "tenetmap", "unrecognized arguments: "+strings.Join(extra, " "))
	}
	for _, o := range cmd.options {
		if !o.flag && !result.has(o.dest) && o.def != "" {
			result.values[o.dest] = o.def
		}
	}
	return result
}
