package service

import "errors"

var (
	ErrDeleteCommentForbidden   = errors.New("delete comment forbidden")
	ErrDeleteCommentNotFound    = errors.New("delete comment not found")
	ErrDeleteCommentNoOperator  = errors.New("delete comment missing operator")
)
