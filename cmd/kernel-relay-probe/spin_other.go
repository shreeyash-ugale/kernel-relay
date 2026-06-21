//go:build !linux

package main

import (
	"errors"
	"time"
)

var errNotLinux = errors.New("kernel-relay-probe needs Linux")

func spin([]int, time.Duration) (map[int]float64, error) { return nil, errNotLinux }
func enableStats() (func() error, error)                 { return nil, errNotLinux }
