package gotest

import "biobuzz/internal/cycle/build"

func fakeExe(p string) *build.Exe { return &build.Exe{Path: p, Stamp: &build.Stamp{}} }
