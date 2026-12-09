package options

import "time"

type Retry struct {
	Attempts int
	Delay    time.Duration
}
