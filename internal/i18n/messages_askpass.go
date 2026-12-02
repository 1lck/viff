package i18n

// Message keys for the in-app SSH_ASKPASS passphrase and confirmation dialogs.
const (
	AskpassTitleAuth       = Key("askpass.title.auth")
	AskpassTitleConfirm    = Key("askpass.title.confirm")
	AskpassTitleNotice     = Key("askpass.title.notice")
	AskpassLabelPassphrase = Key("askpass.label.passphrase")
	AskpassLabelPassword   = Key("askpass.label.password")
	AskpassPlaceholder     = Key("askpass.placeholder")
	AskpassShowSecret      = Key("askpass.showSecret")
	AskpassHintNoSave      = Key("askpass.hint.noSave")
	AskpassContinue        = Key("askpass.button.continue")
)

func init() {
	register(EN, map[Key]string{
		AskpassTitleAuth:       "SSH Authentication",
		AskpassTitleConfirm:    "SSH Host Verification",
		AskpassTitleNotice:     "SSH Notice",
		AskpassLabelPassphrase: "Passphrase",
		AskpassLabelPassword:   "Password",
		AskpassPlaceholder:     "Enter passphrase or password",
		AskpassShowSecret:      "Show passphrase",
		AskpassHintNoSave:      "Viff does not save or log your passphrase.",
		AskpassContinue:        "Continue",
	})
	register(ZHCN, map[Key]string{
		AskpassTitleAuth:       "SSH 身份验证",
		AskpassTitleConfirm:    "SSH 主机验证",
		AskpassTitleNotice:     "SSH 提示",
		AskpassLabelPassphrase: "口令",
		AskpassLabelPassword:   "密码",
		AskpassPlaceholder:     "输入口令或密码",
		AskpassShowSecret:      "显示口令",
		AskpassHintNoSave:      "Viff 不会保存或记录你的口令。",
		AskpassContinue:        "继续",
	})
}
