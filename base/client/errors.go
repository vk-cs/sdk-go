package client

import "fmt"

var ErrOperationFailed = fmt.Errorf("operation failed")

var ErrPageTokenRepeated = fmt.Errorf("page token repeated")
