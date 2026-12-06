package cmd

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// takesDates annotates a command whose arguments are a date, so a lone
// -N among them is a day, as plc's are.
const takesDates = "hr/dates"

// negative prefixes a -N that markNegatives took for a date: no real
// argument holds a NUL, so none can begin with one.
const negative = "\x00"

// markNegatives marks each lone -N among the arguments of a command that
// takesDates, so pflag reads it as an argument rather than an unknown
// shorthand: the allow_negative_numbers plc's clap has. Flag values and
// paths after -- are left as they are; no hr flag is a digit.
func markNegatives(root *cobra.Command, args []string) []string {
	c, _, err := root.Find(args)
	if err != nil {
		return args
	}
	if _, ok := c.Annotations[takesDates]; !ok {
		return args
	}
	lookup := func(f func(*pflag.FlagSet) *pflag.Flag) *pflag.Flag {
		if fl := f(c.Flags()); fl != nil {
			return fl
		}
		return f(c.InheritedFlags())
	}
	out := make([]string, len(args))
	value := false
	for i, a := range args {
		out[i] = a
		switch {
		case value:
			value = false
		case a == "--":
			copy(out[i+1:], args[i+1:])
			return out
		case isNegative(a):
			out[i] = negative + a
		case strings.HasPrefix(a, "--"):
			name, _, inline := strings.Cut(a[2:], "=")
			fl := lookup(func(s *pflag.FlagSet) *pflag.Flag {
				return s.Lookup(name)
			})
			value = !inline && fl != nil && fl.NoOptDefVal == ""
		case strings.HasPrefix(a, "-"):
			for j := 1; j < len(a); j++ {
				fl := lookup(func(s *pflag.FlagSet) *pflag.Flag {
					return s.ShorthandLookup(a[j : j+1])
				})
				if fl == nil || fl.NoOptDefVal == "" {
					value = fl != nil && j == len(a)-1
					break
				}
			}
		}
	}
	return out
}

func isNegative(a string) bool {
	return len(a) > 1 && a[0] == '-' && strings.Trim(a[1:], "0123456789") == ""
}

// unmarkNegatives restores the -N markNegatives marked in args.
func unmarkNegatives(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = strings.TrimPrefix(a, negative)
	}
	return out
}
