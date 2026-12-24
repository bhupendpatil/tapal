//go:build !windows

package main

func holdWindow() {} // Terminal on a Mac keeps the window by itself
