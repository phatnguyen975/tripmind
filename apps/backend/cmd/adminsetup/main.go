package main

import (
	"fmt"
	"os"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
)

func main() {
	provisioned, err := bootstrap.RunInitialAdministratorSetup()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if provisioned {
		fmt.Println("initial administrator setup completed")
		return
	}
	fmt.Println("initial administrator setup skipped; database is already initialized")
}
