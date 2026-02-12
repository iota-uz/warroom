package steps

import (
	"fmt"

	"github.com/iota-uz/warroom/debate"
)

// errUnexpectedResult returns an error for a result type that a step did not expect.
func errUnexpectedResult(step string, result debate.Result) error {
	return fmt.Errorf("%s: unexpected result type %T", step, result)
}
