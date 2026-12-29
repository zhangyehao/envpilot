//go:build !linux && !darwin

package config

import (
	"os"
	"os/exec"
)

func configureCondaCancellation(*exec.Cmd)                    {}
func recordCondaResources(*os.ProcessState, *CondaDiagnostic) {}
