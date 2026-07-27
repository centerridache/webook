package zapx

import (
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type MyCore struct {
	zapcore.Core
}

func (c MyCore) Write(entry zapcore.Entry, fds []zapcore.Field) error {
	for _, fd := range fds {
		if fd.Key == "phone" {
			fd.String = fd.String[:3] + "****" + fd.String[7:]
		}
	}
	return c.Core.Write(entry, fds)
}

func Mask(key string, value string) zap.Field {
	value = value[:3] + "****" + value[7:]
	return zap.Field{
		Key:    key,
		String: value,
	}
}
