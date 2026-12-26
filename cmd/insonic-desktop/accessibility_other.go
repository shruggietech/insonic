//go:build desktop && !linux

// SPDX-License-Identifier: Apache-2.0
package main

func nativeStatusAnnouncer() func(string) { return nil }
