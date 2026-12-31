package main

import (
	"context"

	"biobuzz/internal/daemon"
	"biobuzz/internal/evolve"
)

func init() {
	evolve.Regenerate = func(ctx context.Context) error {
		_, err := daemon.Translate(ctx)
		return err
	}
	evolve.Translate = daemon.TranslateInto
}
