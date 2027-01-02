package errs

import (
	"errors"
	"fmt"
)

var ParamErr = errors.New("参数错误")

func NewParamErr(val string) error {
	return fmt.Errorf("%s: %w", val, ParamErr)
}
