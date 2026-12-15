// Command tripmind-eval runs the shared planner on a published evaluation
// batch.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
)

// The exit codes of the Evaluation CLI contract.
const (
	exitDone       = 0
	exitIncomplete = 1
	exitRejected   = 2
)

const usage = `usage: tripmind-eval --data <dir> --requests <file> --calendar <file> --out <dir>
       tripmind-eval --help

  --data <dir>        checked dataset with weather.json
  --requests <file>   requests in JSONL
  --calendar <file>   verified holiday calendar release, repeatable
  --out <dir>         new output directory
  --help              print this usage and exit

The model is configured with AGENT_MODEL_ENDPOINT, AGENT_MODEL_ID,
AGENT_MODEL_API_KEY and AGENT_MODEL_PROFILE_VERSION.
Exit codes: 0 completed, 1 incomplete batch, 2 rejected before planning.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, config.Environment))
}

type options struct {
	inputs evaluation.Inputs
	out    string
}

// run returns the exit code of one invocation.
func run(args []string, stdout, stderr io.Writer, environment func() (config.Settings, error)) int {
	o, err := parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		_, _ = io.WriteString(stdout, usage)
		return exitDone
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "%v\n%s", err, usage)
		return exitRejected
	}
	if err := prepare(o, environment); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return exitRejected
	}
	_, _ = fmt.Fprintln(stderr, "the batch is accepted, but batch execution is not available yet: no evidence was written")
	return exitIncomplete
}

func parse(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("tripmind-eval", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	value := func(name string, set func(string) error) {
		flags.Func(name, "", func(v string) error {
			if v == "" {
				return errors.New("the value is empty")
			}
			return set(v)
		})
	}
	once := func(name string, target *string) {
		value(name, func(v string) error {
			if *target != "" {
				return errors.New("the flag is repeated")
			}
			*target = v
			return nil
		})
	}
	once("data", &o.inputs.DataDir)
	once("requests", &o.inputs.RequestsFile)
	once("out", &o.out)
	value("calendar", func(v string) error {
		o.inputs.CalendarFiles = append(o.inputs.CalendarFiles, v)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if flags.NArg() > 0 {
		return o, errors.New("unexpected positional argument")
	}
	for _, required := range []struct {
		name  string
		given bool
	}{
		{"--data", o.inputs.DataDir != ""},
		{"--requests", o.inputs.RequestsFile != ""},
		{"--calendar", len(o.inputs.CalendarFiles) > 0},
		{"--out", o.out != ""},
	} {
		if !required.given {
			return o, fmt.Errorf("%s is required", required.name)
		}
	}
	return o, nil
}

// prepare accepts every setting and input before it reserves the output.
func prepare(o options, environment func() (config.Settings, error)) error {
	get, err := environment()
	if err != nil {
		return err
	}
	// Batch execution passes this configuration to the model adapter.
	if _, err := get.AgentModel(); err != nil {
		return err
	}
	if _, err := evaluation.LoadBatch(o.inputs); err != nil {
		return err
	}
	return evaluation.ReserveOutput(o.out, o.inputs.DataDir)
}
