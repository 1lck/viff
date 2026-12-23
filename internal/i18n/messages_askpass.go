package i18n

// Message keys for the in-app SSH_ASKPASS / GIT_ASKPASS authentication dialogs.
const (
	AskpassTitleAuth             = Key("askpass.title.auth")
	AskpassTitleGitAuth          = Key("askpass.title.gitAuth")
	AskpassTitleConfirm          = Key("askpass.title.confirm")
	AskpassTitleNotice           = Key("askpass.title.notice")
	AskpassLabelPassphrase       = Key("askpass.label.passphrase")
	AskpassLabelPassword         = Key("askpass.label.password")
	AskpassLabelUsername         = Key("askpass.label.username")
	AskpassPlaceholder           = Key("askpass.placeholder")
	AskpassPlaceholderUsername   = Key("askpass.placeholder.username")
	AskpassPlaceholderPassword   = Key("askpass.placeholder.password")
	AskpassShowSecret            = Key("askpass.showSecret")
	AskpassShowPassword          = Key("askpass.showPassword")
	AskpassHintNoSave            = Key("askpass.hint.noSave")
	AskpassHintCredentialsNoSave = Key("askpass.hint.credentialsNoSave")
	AskpassContinue              = Key("askpass.button.continue")
)

func init() {
	register(EN, map[Key]string{
		AskpassTitleAuth:             "SSH Authentication",
		AskpassTitleGitAuth:          "Git Authentication",
		AskpassTitleConfirm:          "SSH Host Verification",
		AskpassTitleNotice:           "SSH Notice",
		AskpassLabelPassphrase:       "Passphrase",
		AskpassLabelPassword:         "Password",
		AskpassLabelUsername:         "Username",
		AskpassPlaceholder:           "Enter passphrase or password",
		AskpassPlaceholderUsername:   "Enter username",
		AskpassPlaceholderPassword:   "Enter password or token",
		AskpassShowSecret:            "Show passphrase",
		AskpassShowPassword:          "Show password",
		AskpassHintNoSave:            "Viff does not save or log your passphrase.",
		AskpassHintCredentialsNoSave: "Viff does not save or log your credentials.",
		AskpassContinue:              "Continue",
	})
	register(ZHCN, map[Key]string{
		AskpassTitleAuth:             "SSH 身份验证",
		AskpassTitleGitAuth:          "Git 身份验证",
		AskpassTitleConfirm:          "SSH 主机验证",
		AskpassTitleNotice:           "SSH 提示",
		AskpassLabelPassphrase:       "口令",
		AskpassLabelPassword:         "密码",
		AskpassLabelUsername:         "用户名",
		AskpassPlaceholder:           "输入口令或密码",
		AskpassPlaceholderUsername:   "输入用户名",
		AskpassPlaceholderPassword:   "输入密码或访问令牌",
		AskpassShowSecret:            "显示口令",
		AskpassShowPassword:          "显示密码",
		AskpassHintNoSave:            "Viff 不会保存或记录你的口令。",
		AskpassHintCredentialsNoSave: "Viff 不会保存或记录你的凭据。",
		AskpassContinue:              "继续",
	})
}
