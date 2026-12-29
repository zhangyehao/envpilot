// Stand-in for the two native Windows executables in test-conda-update.ps1.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	path := filepath.Join(filepath.Dir(os.Args[0]), "upgraded")
	if os.Args[1] == "--version" {
		if strings.EqualFold(filepath.Base(os.Args[0]), "conda.exe") {
			fmt.Println("conda 25.1.0")
		} else if _, err := os.Stat(path); err == nil {
			fmt.Println("2.10.0")
		} else {
			fmt.Println("1.5.12")
		}
		return
	}
	scenario := os.Getenv("TEST_BASE_SCENARIO")
	if scenario == "http" {
		fmt.Println(`{"exception_name":"CondaHTTPError","error":"private-channel-fixture"}`)
		os.Exit(1)
	}
	if scenario == "blocked" {
		fmt.Println(`{"exception_name":"LibMambaUnsatisfiableError"}`)
		os.Exit(1)
	}
	if !strings.Contains(strings.Join(os.Args, " "), "--dry-run") {
		if scenario == "error" {
			os.Exit(39)
		}
		if scenario == "ok" {
			if err := os.WriteFile(path, nil, 0600); err != nil {
				panic(err)
			}
		}
	}
	fmt.Println(`{"success":true,"actions":{"LINK":[{"name":"mamba","version":"2.10.0","build_string":"py_0"}],"UNLINK":[{"name":"mamba","version":"1.5.12"}]}}`)
}
