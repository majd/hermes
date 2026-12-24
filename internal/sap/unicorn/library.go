package unicorn

import (
	"context"
	"os"

	"github.com/majd/hermes/internal/unicornruntime"
)

type library = unicornruntime.Library

func openLibrary(ctx context.Context) (library, error) {
	return unicornruntime.Open(ctx, os.Getenv("HERMES_UNICORN_LIBRARY"))
}
