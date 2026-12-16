// Command tripmind-eval runs the shared planner on a published evaluation
// batch.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/phatnguyen975/tripmind/backend/internal/adapters/model"
	"github.com/phatnguyen975/tripmind/backend/internal/config"
	"github.com/phatnguyen975/tripmind/backend/internal/evaluation"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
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
  --debug             write sanitized planning diagnostics to stderr
  --help              print this usage and exit

The model is configured with AGENT_MODEL_ENDPOINT, AGENT_MODEL_ID,
AGENT_MODEL_API_KEY and AGENT_MODEL_PROFILE_VERSION.
Exit codes: 0 completed, 1 incomplete batch, 2 rejected before planning.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, config.Environment, buildInfo())
	stop()
	os.Exit(code)
}

type options struct {
	inputs evaluation.Inputs
	out    string
	debug  bool
}

// build identifies the code of the running command.
type build struct {
	revision string
	modified bool
}

// buildInfo reads what the Go toolchain recorded from version control.
func buildInfo() build {
	var out build
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return out
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			out.revision = setting.Value
		case "vcs.modified":
			out.modified = setting.Value == "true"
		}
	}
	return out
}

// run returns the exit code of one invocation.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, environment func() (config.Settings, error), code build) int {
	o, err := parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		_, _ = io.WriteString(stdout, usage)
		return exitDone
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "%v\n%s", err, usage)
		return exitRejected
	}
	prepared, err := prepare(o, environment, code)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return exitRejected
	}
	if o.debug {
		prepared.planner.Debug = slog.New(slog.NewJSONHandler(stderr, nil))
	}
	if err := prepared.execute(ctx, o.out); err != nil {
		_, _ = fmt.Fprintln(stderr, "the batch is incomplete:", diagnostic(err))
		return exitIncomplete
	}
	return exitDone
}

func parse(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("tripmind-eval", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&o.debug, "debug", false, "")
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

// batchRun is an accepted invocation.
type batchRun struct {
	batch      evaluation.Batch
	planner    evaluation.Planner
	provenance evaluation.Provenance
}

// prepare accepts every setting and input before it reserves the output.
func prepare(o options, environment func() (config.Settings, error), code build) (batchRun, error) {
	var none batchRun
	get, err := environment()
	if err != nil {
		return none, err
	}
	settings, err := get.AgentModel()
	if err != nil {
		return none, err
	}
	batch, err := evaluation.LoadBatch(o.inputs)
	if err != nil {
		return none, err
	}
	// A request whose scope cannot be built is rejected here, not mid-batch.
	for _, request := range batch.Requests {
		if _, err := evaluation.NewScope(batch, request, nil); err != nil {
			return none, fmt.Errorf("requests file line %d: %w", request.Line, err)
		}
	}
	inputs, err := evaluation.HashInputs(o.inputs, batch)
	if err != nil {
		return none, err
	}
	profile := model.PinnedProfile(settings.ProfileVersion, settings.Endpoint, settings.Model, planning.AgentPromptRevision)
	client, err := model.NewClient(model.Config{Profile: profile, APIKey: settings.APIKey})
	if err != nil {
		return none, err
	}
	if code.revision == "" {
		return none, errors.New("this build records no version control revision, so its evidence could not be traced; build it from a Git checkout")
	}
	if err := evaluation.ReserveOutput(o.out, o.inputs.DataDir); err != nil {
		return none, err
	}
	return batchRun{
		batch:   batch,
		planner: evaluation.Planner{Model: client, Profile: profile},
		provenance: evaluation.Provenance{
			CodeRevision: code.revision, ModifiedTree: code.modified, Model: profile, Inputs: inputs,
		},
	}, nil
}

// errPlanning stands for a planner error, whose text could hold provider
// material.
var errPlanning = errors.New("a request could not be planned")

// requestError is why a batch stopped at one of its requests.
type requestError struct {
	id    string
	cause error
}

func (e requestError) Error() string { return fmt.Sprintf("request %q: %v", e.id, e.cause) }

func (e requestError) Unwrap() error { return e.cause }

// execute runs the batch and exports it. A cancelled batch writes no manifest.
func (b batchRun) execute(ctx context.Context, out string) error {
	runs, err := b.planner.Run(ctx, b.batch)
	switch {
	case err == nil:
		return evaluation.Export(out, runs, b.provenance)
	case errors.Is(err, context.Canceled):
		// A cancellation is not about the request it lands on.
		return err
	case !errors.Is(err, evaluation.ErrProviderStopped) && !errors.Is(err, evaluation.ErrEvidenceIntegrity):
		err = errPlanning
	}
	// Any other error of Run comes with the request it stopped at, last.
	return requestError{runs[len(runs)-1].RequestID, err}
}

// diagnostic is what stderr says about an incomplete batch.
func diagnostic(err error) string {
	var at requestError
	if errors.As(err, &at) {
		return fmt.Sprintf("%s (request %q)", diagnostic(at.cause), at.id)
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "it was cancelled"
	case errors.Is(err, evaluation.ErrProviderStopped):
		return "the provider refused further work at its spending cap or quota"
	case errors.Is(err, evaluation.ErrEvidenceIntegrity):
		return "the run evidence is incomplete"
	default:
		return err.Error()
	}
}
