// Package flagx extends to capabilities of flags to also be able to read
// from environment variables.  This comes in handy when dockerizing
// applications.
package flagx

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
)

func illegalToUnderscore(r rune) rune {
	switch {
	case r >= 'A' && r <= 'Z':
		return r
	case r >= '0' && r <= '9':
		return r
	default:
		return '_'
	}
}

// MakeShellVariableName makes every passed-in string match the regexp
// [A-Z_][A-Z0-9_]* Characters in shell variable names should be part of the
// portable character set (defined to be [A-Z0-9_] in
// https://pubs.opengroup.org/onlinepubs/000095399/basedefs/xbd_chap08.html) and
// may not begin with a digit.
func MakeShellVariableName(flagName string) string {
	newName := strings.Map(illegalToUnderscore, strings.ToUpper(flagName))
	if len(newName) > 0 && newName[0] >= '0' && newName[0] <= '9' {
		newName = "_" + newName
	}
	return newName
}

// AssignedFlags returns a map[string]struct{} where every key in the map is the
// name of a flag in the passed-in FlagSet that was explicitly set on the
// command-line.
func AssignedFlags(flagSet *flag.FlagSet) map[string]struct{} {
	specifiedFlags := make(map[string]struct{})
	flagSet.Visit(func(f *flag.Flag) { specifiedFlags[f.Name] = struct{}{} })
	return specifiedFlags
}

// ArgsFromEnv will expand command-line argument parsing to include setting the
// values of flags from their corresponding environment variables. The
// environment variable for an argument is the upper-case version of the
// command-line flag.
//
// If you have two flags that map to the same environment variable string (like
// "-a" and "-A"), then the behavior of this function is unspecified and should
// not be relied upon. Also, your flags should have more descriptive names.
func ArgsFromEnv(flagSet *flag.FlagSet) error {
	return ArgsFromEnvWithLog(flagSet, true)
}

// ArgsFromEnvWithLog operates as ArgsFromEnv with an additional option to
// disable logging of all flag values. This is helpful for command line
// applications that wish to disable extra argument logging.
func ArgsFromEnvWithLog(flagSet *flag.FlagSet, logArgs bool) error {
	return ArgsFromEnvWithLookup(flagSet, logArgs, ArgsFromEnvLookupDefault)
}

// ArgsFromEnvLookupFunc is the lookup function used by [ArgsFromEnvWithLookup]
// that performs the following operations: (1) it maps the flag name to the
// corresponding environment variable name and (2) it looks up the variable.
//
// It returns false when the flag has no corresponding variable or when the
// variable is not set: in both cases, the flag is left alone. When it returns
// true, envName is used only in log and error messages.
type ArgsFromEnvLookupFunc func(flagName string) (envName, envValue string, found bool)

// ArgsFromEnvLookupDefault is the default [ArgsFromEnvLookupFunc]. It uses the
// [MakeShellVariableName] to map the flag name to the environment variable name,
// and it uses the [os.LookupEnv] to look it up. This implementation maps every flag
// in the [*flag.FlagSet] to an environment variable.
func ArgsFromEnvLookupDefault(flagName string) (string, string, bool) {
	envName := MakeShellVariableName(flagName)
	envValue, found := os.LookupEnv(envName)
	return envName, envValue, found
}

// ArgsFromEnvWithLookup operates as ArgsFromEnvWithLog except that lookup
// maps each flag to an environment variable and reads it (see
// [ArgsFromEnvLookupFunc]).
//
// If lookup maps two flags to the same environment variable, the behavior
// is unspecified and should not be relied upon.
//
// When logArgs is true, the final value of every flag is logged, including
// values read from the environment. Pass false when a flag may hold a secret
// (e.g., an API key).
func ArgsFromEnvWithLookup(flagSet *flag.FlagSet, logArgs bool, lookup ArgsFromEnvLookupFunc) error {
	// Allow environment variables to be used for unspecified commandline flags.
	// Track what flags were explicitly set so that we won't override those flags.
	specifiedFlags := AssignedFlags(flagSet)

	// Set each flag that was not explicitly set and for which lookup finds
	// an environment variable. Do not override explicitly set flags.
	var errv []error
	flagSet.VisitAll(func(f *flag.Flag) {
		if envVarName, val, ok := lookup(f.Name); ok {
			// The rationale of warning here is to inform the operator that their setting
			// of the environment variable has been overridden by flags, which probably isn't
			// what the operator wants, especially if they are different.
			//
			// The warning and the error name the flag and the variable but do not
			// include the value, which may be sensitive (e.g., an API key). The names
			// are enough to understand what went wrong. That said, if the Set method of a
			// custom flag.Value returns an error that includes the value, our error
			// includes it too.
			if _, specified := specifiedFlags[f.Name]; specified {
				log.Printf("WARNING: Not overriding flag -%s with evironment variable %s\n", f.Name, envVarName)
			} else if setErr := f.Value.Set(val); setErr != nil {
				err := fmt.Errorf("could not set argument %s to the value of environment variable %s (err: %w)", f.Name, envVarName, setErr)
				errv = append(errv, err)
			}
		}
		if logArgs {
			log.Printf("Argument %s=%v\n", f.Name, f.Value)
		}
	})
	return errors.Join(errv...) // nil when errv is empty
}
