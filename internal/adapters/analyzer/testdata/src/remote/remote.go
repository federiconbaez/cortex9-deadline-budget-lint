package remote

import (
	"context"
	"time"
)

// Fetch se arma su propio timeout de 10 s sobre el ctx que recibe.
func Fetch(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	<-ctx.Done()
	return ctx.Err()
}

// Relay solo pasa el ctx: hereda la necesidad de Fetch.
func Relay(ctx context.Context) error { return Fetch(ctx) }
