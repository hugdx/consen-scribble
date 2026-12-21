//go:build !windows

package main

import (
	"cmp"
	"os"
)

func systemLanguage() string {
	return cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"), "en")
}
