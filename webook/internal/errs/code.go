package errs

const (
	// CommonInvalidInput 任何模块都可以使用的表达输入错误
	CommonInvalidInput        = 400001
	CommonInternalServerError = 500001
)

// 用户模块
const (
	// UserInputValid 用户模块输入错误，这是一个含糊的错误
	UserInputValid          = 401001
	UserInternalServerError = 501001
	// UserInvalidOrPassword 用户不存在或者密码错误，这个需要小心
	// 防止有人乱搞，通过用户名来判断是否存在用户
	UserInvalidOrPassword = 401002
)

const (
	ArticleInvalidInput        = 402001
	ArticleInternalServerError = 502001
)
