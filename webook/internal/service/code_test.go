package service

import (
	"errors"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/internal/repository/cache"
)

func TestCodeErrorsAreAliasedAcrossLayers(t *testing.T) {
	assert.True(t, errors.Is(cache.ErrCodeSendTooMany, repository.ErrCodeSendTooMany))
	assert.True(t, errors.Is(cache.ErrCodeSendTooMany, ErrCodeSendTooMany))
	assert.True(t, errors.Is(cache.ErrCodeVerifyTooManyTimes, repository.ErrCodeVerifyTooManyTimes))
	assert.True(t, errors.Is(cache.ErrCodeVerifyTooManyTimes, ErrCodeVerifyTooManyTimes))
	assert.True(t, errors.Is(cache.ErrUnknownForCode, repository.ErrUnknownForCode))
}

func TestCodeService_GenerateCodeFormat(t *testing.T) {
	svc := &CodeServiceStruct{}
	re := regexp.MustCompile(`^\d{6}$`)
	seen := make(map[string]struct{}, 20)
	for i := 0; i < 20; i++ {
		c := svc.generateCode()
		assert.Regexp(t, re, c)
		seen[c] = struct{}{}
	}
	assert.Greater(t, len(seen), 1, "crypto/rand should generate non-constant codes")
}
