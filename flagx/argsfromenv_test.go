package flagx_test

import (
	"errors"
	"flag"
	"log"
	"testing"

	"github.com/m-lab/go/flagx"
	"github.com/m-lab/go/osx"
)

func TestArgsFromEnvDefaults(t *testing.T) {
	flagSet := flag.NewFlagSet("test_flags", flag.ContinueOnError)
	flagVal := flagSet.String("pusher_util_test_var", "default", "")
	flagSet.Parse([]string{})
	if err := flagx.ArgsFromEnv(flagSet); err != nil {
		t.Error(err)
	}
	if *flagVal != "default" {
		t.Error("Bad flag value", *flagVal)
	}
}

func TestArgsFromEnvSpecifiedNoEnv(t *testing.T) {
	flagSet := flag.NewFlagSet("test_flags", flag.ContinueOnError)
	flagVal := flagSet.String("pusher_util_test_var", "default", "")
	flagSet.Parse([]string{"-pusher_util_test_var=value_from_cmdline"})
	if err := flagx.ArgsFromEnv(flagSet); err != nil {
		t.Error(err)
	}
	if *flagVal != "value_from_cmdline" {
		t.Error("Bad flag value", *flagVal)
	}
}

func TestArgsFromEnvNotSpecifiedYesEnv(t *testing.T) {
	flagSet := flag.NewFlagSet("test_flags", flag.ContinueOnError)
	flagVal := flagSet.String("pusher_util_test_var", "default", "")
	revert := osx.MustSetenv("PUSHER_UTIL_TEST_VAR", "value_from_env")
	defer revert()
	flagSet.Parse([]string{})
	if err := flagx.ArgsFromEnv(flagSet); err != nil {
		t.Error(err)
	}
	if *flagVal != "value_from_env" {
		t.Error("Bad flag value", *flagVal)
	}
}

func TestArgsFromEnvWontOverride(t *testing.T) {
	flagSet := flag.NewFlagSet("test_flags", flag.ContinueOnError)
	flagVal := flagSet.String("pusher_util_test_var", "default", "")
	revert := osx.MustSetenv("PUSHER_UTIL_TEST_VAR", "value_from_env")
	defer revert()
	flagSet.Parse([]string{"-pusher_util_test_var=value_from_cmdline"})
	if err := flagx.ArgsFromEnv(flagSet); err != nil {
		t.Error(err)
	}
	if *flagVal != "value_from_cmdline" {
		t.Error("Bad flag value", *flagVal)
	}
}

func TestArgsFromEnvWithBadEnv(t *testing.T) {
	flagSet := flag.NewFlagSet("test_flags", flag.ContinueOnError)
	flagVal := flagSet.Int("pusher_util_test_var", 1, "")
	revert := osx.MustSetenv("PUSHER_UTIL_TEST_VAR", "bad_value_from_env")
	defer revert()
	flagSet.Parse([]string{""})
	err := flagx.ArgsFromEnv(flagSet)
	if err == nil {
		t.Error("Should have had an error")
	} else {
		log.Printf("After an invalid Set() (err=%q), the flag is %d\n", err, *flagVal)
	}
}

func TestArgsFromEnvIllegalCharsInFlag(t *testing.T) {
	flagSet := flag.NewFlagSet("test_flags", flag.ContinueOnError)
	flagVal := flagSet.String("2pusher:util-test.var1", "default", "")
	revert := osx.MustSetenv("_2PUSHER_UTIL_TEST_VAR1", "value_from_env")
	defer revert()
	flagSet.Parse([]string{})
	if err := flagx.ArgsFromEnv(flagSet); err != nil {
		t.Error(err)
	}
	if *flagVal != "value_from_env" {
		t.Error("Bad flag value", *flagVal)
	}
}

// failingValue is a [flag.Value] whose Set always returns err.
type failingValue struct {
	err error
}

func (v *failingValue) String() string { return "" }

func (v *failingValue) Set(string) error { return v.err }

func TestArgsFromEnvWithLookup(t *testing.T) {
	errA := errors.New("cannot set a")
	errB := errors.New("cannot set b")

	// The lookup maps "key" to API_KEY, "a" to A, "b" to B, and does
	// not map "type". It reads values from env, not from the environment.
	mapping := map[string]string{"key": "API_KEY", "a": "A", "b": "B"}

	type testCase struct {
		name     string
		args     []string
		env      map[string]string
		wantKey  string
		wantType string
		wantErrs []error // nil means expecting a nil error
	}

	cases := []testCase{{
		name:     "nothing in the environment",
		env:      map[string]string{},
		wantKey:  "",
		wantType: "physical",
	}, {
		name:     "the lookup renames the variable",
		env:      map[string]string{"API_KEY": "secret"},
		wantKey:  "secret",
		wantType: "physical",
	}, {
		name:     "the lookup does not map the flag",
		env:      map[string]string{"TYPE": "virtual"},
		wantKey:  "",
		wantType: "physical",
	}, {
		name:     "an explicitly set flag wins over the environment",
		args:     []string{"-key", "fromflag"},
		env:      map[string]string{"API_KEY": "secret"},
		wantKey:  "fromflag",
		wantType: "physical",
	}, {
		name:     "errors from Set are joined",
		env:      map[string]string{"A": "x", "B": "y"},
		wantKey:  "",
		wantType: "physical",
		wantErrs: []error{errA, errB},
	}}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flagSet := flag.NewFlagSet("test_flags", flag.ContinueOnError)
			key := flagSet.String("key", "", "")
			machineType := flagSet.String("type", "physical", "")
			flagSet.Var(&failingValue{errA}, "a", "")
			flagSet.Var(&failingValue{errB}, "b", "")
			if err := flagSet.Parse(tc.args); err != nil {
				t.Fatal(err)
			}

			lookup := func(flagName string) (string, string, bool) {
				envName, mapped := mapping[flagName]
				if !mapped {
					return "", "", false
				}
				envValue, found := tc.env[envName]
				return envName, envValue, found
			}
			err := flagx.ArgsFromEnvWithLookup(flagSet, false, lookup)

			switch {
			case len(tc.wantErrs) <= 0 && err != nil:
				t.Fatal("expected nil error, got", err)
			case len(tc.wantErrs) > 0 && err == nil:
				t.Fatal("expected an error, got nil")
			}
			for _, want := range tc.wantErrs {
				if !errors.Is(err, want) {
					t.Errorf("expected %v to wrap %v", err, want)
				}
			}
			if *key != tc.wantKey {
				t.Errorf("key: expected %q, got %q", tc.wantKey, *key)
			}
			if *machineType != tc.wantType {
				t.Errorf("type: expected %q, got %q", tc.wantType, *machineType)
			}
		})
	}
}
