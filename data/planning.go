package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		var failed *exec.ExitError
		if errors.As(err, &failed) && failed.ExitCode() > 0 {
			os.Exit(failed.ExitCode())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: go run ./data/planning.go <command> -version <release> [-calendar <path>]")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	cmd := exec.Command("go", importerArgs(root, args)...)
	cmd.Dir = filepath.Join(root, "apps", "backend")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func importerArgs(root string, args []string) []string {
	command := args[0]
	result := []string{"run", "./cmd/dataimport", command}
	var version string
	for i := 1; i < len(args); i++ {
		arg := args[i]
		name, value, inline := strings.Cut(arg, "=")
		if name != "-version" && name != "-calendar" || !inline && i+1 == len(args) {
			result = append(result, arg)
			continue
		}
		if !inline {
			i++
			value = args[i]
		}
		if name == "-version" {
			version = value
		} else if value != "" && !filepath.IsAbs(value) {
			value = filepath.Join(root, value)
		}
		result = append(result, name, value)
	}
	if command != "seed-calendars" {
		result = append(result, "-root", filepath.Join(root, "data", "checked-data"), "-images", filepath.Join(root, ".agenix", "images"))
		if version != "" {
			result = append(result, "-review", filepath.Join(root, ".agenix", "data-inputs", version))
		}
	}
	return result
}
