package context

import (
	"context"
	"testing"
)

func TestContext(t *testing.T) {
	ctx := context.WithValue(context.Background(),
		"key1", "value1")
	val := ctx.Value("key1")
	t.Log(val)
}
