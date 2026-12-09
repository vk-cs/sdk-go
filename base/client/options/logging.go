package options

import (
	"log/slog"

	"github.com/vk-cs/sdk-go/base"
)

type Logging struct {
	Logger base.Logger
	Level  slog.Level
}
