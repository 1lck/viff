package i18n

// Messages for repositories opened over SSH. The first version is read-only:
// the wording says so wherever a write action would otherwise be expected, so
// a missing button reads as a deliberate limit rather than a broken feature.
const (
	AppNoticeRemoteRefreshFailed = Key("app.notice.remoteRefreshFailed")
	AppNoticeReadOnlyRemote      = Key("app.notice.readOnlyRemote")
	AppNoticeReadOnlyRemoteBody  = Key("app.notice.readOnlyRemoteBody")

	AppErrorReadOnlyRemote = Key("app.error.readOnlyRemote")
	AppErrorSSHMissing     = Key("app.error.sshMissing")
	AppErrorSSHConnect     = Key("app.error.sshConnect")
	AppErrorSSHAuth        = Key("app.error.sshAuth")
	AppErrorSSHHostKey     = Key("app.error.sshHostKey")
	AppErrorSSHGitMissing  = Key("app.error.sshGitMissing")

	RemoteDialogTitle           = Key("remote.dialog.title")
	RemoteDialogHost            = Key("remote.dialog.host")
	RemoteDialogHostPlaceholder = Key("remote.dialog.hostPlaceholder")
	RemoteDialogPath            = Key("remote.dialog.path")
	RemoteDialogPathPlaceholder = Key("remote.dialog.pathPlaceholder")
	RemoteDialogNote            = Key("remote.dialog.note")
	RemoteDialogOpen            = Key("remote.dialog.open")
	RemoteDialogInvalidHost     = Key("remote.dialog.invalidHost")
	RemoteDialogInvalidPath     = Key("remote.dialog.invalidPath")

	ChromeMenuOpenRemote       = Key("chrome.menu.openRemote")
	WelcomeOpenRemote          = Key("welcome.openRemote")
	ChromeStatusReadOnly       = Key("chrome.status.readOnlyRemote")
	ChromeTipReadOnlyRemote    = Key("chrome.tip.readOnlyRemote")
	ChromeStatusRemoteWritable = Key("chrome.status.writableRemote")
	ChromeTipRemoteWritable    = Key("chrome.tip.writableRemote")

	WorkspaceBannerRemoteTitle         = Key("workspace.banner.remoteTitle")
	WorkspaceBannerRemoteBody          = Key("workspace.banner.remoteBody")
	WorkspaceBannerRemoteWritableTitle = Key("workspace.banner.remoteWritableTitle")
	WorkspaceBannerRemoteWritableBody  = Key("workspace.banner.remoteWritableBody")
	WorkspaceTipReadOnly               = Key("workspace.tip.readOnlyRemote")
	WorkspaceRemoteCommitHint          = Key("workspace.remote.commitHint")
	WorkspaceRemoteCommitBody          = Key("workspace.remote.commitBody")

	RemoteUnlockButton      = Key("remote.unlock.button")
	RemoteLockButton        = Key("remote.lock.button")
	RemoteTerminalButton    = Key("remote.terminal.button")
	RemoteUnlockDialogTitle = Key("remote.unlock.dialogTitle")
	RemoteUnlockDialogBody  = Key("remote.unlock.dialogBody")
	RemoteUnlockConfirm     = Key("remote.unlock.confirm")
	RemoteNoticeUnlocked    = Key("remote.notice.unlocked")
	RemoteNoticeLocked      = Key("remote.notice.locked")
)

func init() {
	register(EN, map[Key]string{
		AppNoticeRemoteRefreshFailed: "Cannot refresh the remote repository",
		AppNoticeReadOnlyRemote:      "Remote repository is read-only",
		AppNoticeReadOnlyRemoteBody:  "Viff opened this repository over SSH for viewing. Edit and commit on the server or in another terminal.",

		AppErrorReadOnlyRemote: "This remote repository is read-only in Viff. Change it on the server or in another terminal.",
		AppErrorSSHMissing:     "SSH was not found. Install an OpenSSH client (Windows: Settings > Apps > Optional Features > OpenSSH Client) and try again.",
		AppErrorSSHConnect:     "Viff could not reach the server. Check the host, port and network, then try again.",
		AppErrorSSHAuth:        "SSH authentication failed. Load a key into ssh-agent or set IdentityFile in ~/.ssh/config; Viff does not show password prompts.",
		AppErrorSSHHostKey:     "The server's host key is not trusted yet. Run `ssh <host>` once in a terminal, confirm the key, then try again.",
		AppErrorSSHGitMissing:  "Git is not installed on the server, or the non-interactive SSH PATH cannot find it.",

		RemoteDialogTitle:           "Open Remote Repository",
		RemoteDialogHost:            "Host",
		RemoteDialogHostPlaceholder: "dev or me@host:2222",
		RemoteDialogPath:            "Repository path",
		RemoteDialogPathPlaceholder: "/srv/app",
		RemoteDialogNote:            "Read-only over SSH. Viff uses the system ssh and your ~/.ssh/config; the host key must be trusted and a key must be loaded into ssh-agent.",
		RemoteDialogOpen:            "Open",
		RemoteDialogInvalidHost:     "Enter a host such as dev or me@host:2222.",
		RemoteDialogInvalidPath:     "Enter an absolute path on the server, such as /srv/app.",

		ChromeMenuOpenRemote:       "Open Remote Repository…",
		WelcomeOpenRemote:          "Open Remote",
		ChromeStatusReadOnly:       "SSH · read-only",
		ChromeTipReadOnlyRemote:    "Only viewing is available for a repository opened over SSH.\nClick to enable session-scoped Git writes.",
		ChromeStatusRemoteWritable: "SSH · writable",
		ChromeTipRemoteWritable:    "Session-scoped Git writes are enabled over SSH.\nClick to lock back to read-only.",

		WorkspaceBannerRemoteTitle:         "Remote repository (read-only)",
		WorkspaceBannerRemoteBody:          "Git runs on %s. Enable session writes to stage, commit, fetch, pull and push, or open an SSH terminal.",
		WorkspaceBannerRemoteWritableTitle: "Remote writes enabled (this session)",
		WorkspaceBannerRemoteWritableBody:  "Git write commands run on %s. Re-locks automatically when you switch or close this repository.",
		WorkspaceTipReadOnly:               "Not available for a read-only remote repository.",
		WorkspaceRemoteCommitHint:          "This repository is open read-only.",
		WorkspaceRemoteCommitBody:          "Viff shows the server's Git state without changing it. Click Enable Writes… above to stage and commit for this session, or open an SSH terminal.",

		RemoteUnlockButton:      "Enable Writes…",
		RemoteLockButton:        "Lock Read-Only",
		RemoteTerminalButton:    "SSH Terminal",
		RemoteUnlockDialogTitle: "Enable Remote Git Writes",
		RemoteUnlockDialogBody:  "Allow staging, committing, branch/tag updates, stash, fetch, pull and push on %s for this session?\n\nCommands execute directly on the remote server via SSH. Closing or switching repositories automatically locks it back to read-only. Local-disk features (in-app file/conflict editor, local Shelf, worktrees and submodules) stay disabled.",
		RemoteUnlockConfirm:     "Enable Writes",
		RemoteNoticeUnlocked:    "Remote Git writes enabled for this session",
		RemoteNoticeLocked:      "Remote repository locked back to read-only",
	})
	register(ZHCN, map[Key]string{
		AppNoticeRemoteRefreshFailed: "无法刷新远程仓库",
		AppNoticeReadOnlyRemote:      "远程仓库为只读",
		AppNoticeReadOnlyRemoteBody:  "Viff 通过 SSH 以只读方式打开了此仓库供查看。请在服务器上或其他终端里修改和提交。",

		AppErrorReadOnlyRemote: "此远程仓库在 Viff 中为只读。请在服务器上或其他终端里修改。",
		AppErrorSSHMissing:     "找不到 ssh。请安装 OpenSSH 客户端（Windows：设置 > 应用 > 可选功能 > OpenSSH 客户端）后重试。",
		AppErrorSSHConnect:     "Viff 无法连接到服务器。请检查主机、端口和网络后重试。",
		AppErrorSSHAuth:        "SSH 认证失败。请把密钥加载到 ssh-agent，或在 ~/.ssh/config 里设置 IdentityFile；Viff 不提供密码输入框。",
		AppErrorSSHHostKey:     "服务器的主机密钥尚未被信任。请先在终端执行一次 `ssh <host>`，确认密钥后重试。",
		AppErrorSSHGitMissing:  "服务器上没有安装 Git，或非交互式 SSH 的 PATH 找不到 git。",

		RemoteDialogTitle:           "打开远程仓库",
		RemoteDialogHost:            "主机",
		RemoteDialogHostPlaceholder: "dev 或 me@host:2222",
		RemoteDialogPath:            "仓库路径",
		RemoteDialogPathPlaceholder: "/srv/app",
		RemoteDialogNote:            "通过 SSH 只读打开。Viff 使用系统 ssh 和你的 ~/.ssh/config；主机密钥需已信任，密钥需已加载到 ssh-agent。",
		RemoteDialogOpen:            "打开",
		RemoteDialogInvalidHost:     "请输入主机，例如 dev 或 me@host:2222。",
		RemoteDialogInvalidPath:     "请输入服务器上的绝对路径，例如 /srv/app。",

		ChromeMenuOpenRemote:       "打开远程仓库…",
		WelcomeOpenRemote:          "打开远程",
		ChromeStatusReadOnly:       "SSH · 只读",
		ChromeTipReadOnlyRemote:    "通过 SSH 打开的仓库默认只读查看。\n点击可在当前会话中启用远程 Git 写入。",
		ChromeStatusRemoteWritable: "SSH · 可写",
		ChromeTipRemoteWritable:    "当前会话已启用 SSH 远程 Git 写入。\n点击可恢复为只读模式。",

		WorkspaceBannerRemoteTitle:         "远程仓库（只读）",
		WorkspaceBannerRemoteBody:          "Git 在 %s 上执行。可在当前会话中启用远程写入以暂存、提交、抓取、拉取与推送，或直接打开 SSH 终端。",
		WorkspaceBannerRemoteWritableTitle: "已启用远程写入（仅当前会话）",
		WorkspaceBannerRemoteWritableBody:  "Git 写操作将在 %s 上执行；切换或关闭此仓库后会自动恢复只读。",
		WorkspaceTipReadOnly:               "只读远程仓库不支持此操作。",
		WorkspaceRemoteCommitHint:          "此仓库当前处于只读模式。",
		WorkspaceRemoteCommitBody:          "Viff 当前仅展示服务器上的 Git 状态。可点击上方「启用远程写入…」在当前会话中暂存与提交，或打开 SSH 终端。",

		RemoteUnlockButton:      "启用远程写入…",
		RemoteLockButton:        "恢复只读",
		RemoteTerminalButton:    "SSH 终端",
		RemoteUnlockDialogTitle: "启用远程 Git 写入",
		RemoteUnlockDialogBody:  "是否在当前会话中允许在 %s 上执行暂存、提交、分支/标签更新、储藏、抓取、拉取与推送？\n\nGit 命令将通过 SSH 直接在远程服务器上执行；关闭或切换仓库后会自动恢复为只读模式。依赖本机磁盘的功能（应用内文件/冲突编辑器、本地暂存架、工作树与子模块）仍保持禁用。",
		RemoteUnlockConfirm:     "启用远程写入",
		RemoteNoticeUnlocked:    "当前会话已启用远程 Git 写入",
		RemoteNoticeLocked:      "远程仓库已恢复为只读模式",
	})
}
