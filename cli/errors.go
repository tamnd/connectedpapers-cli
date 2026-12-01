package cli

import (
	"errors"

	"github.com/tamnd/connectedpapers-cli/connectedpapers"
)

func isNotFound(err error) bool {
	return errors.Is(err, connectedpapers.ErrNotFound)
}

func isBlocked(err error) bool {
	return errors.Is(err, connectedpapers.ErrBlocked)
}
