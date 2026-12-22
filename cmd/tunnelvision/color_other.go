//go:build !windows

package main

import "io"

func enableColor(io.Writer) bool { return true }
