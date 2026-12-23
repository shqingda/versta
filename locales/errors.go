package locales

import (
	"regexp"
	"strings"
	"sync"

	"github.com/egoist/mygo/i18n"
)

// The host and the engine say what failed in English, whoever asked: the
// background serves apps in either language, and a log has one. Error says it
// in the language the app shows.

// errorWords are those messages as they are formatted, each with the Chinese
// one, whose verbs stand for the same values in the same order.
var errorWords = [][2]string{
	// Folders, files and git.
	{"cwd must be absolute", "文件夹要写完整路径"},
	{"cwd and path must be absolute", "文件夹和文件都要写完整路径"},
	{"cwd is required", "没有选择文件夹"},
	{"the agent is not signed in", "这个 Agent 还没有登录"},
	{"cwd: %v", "文件夹打不开：%s"},
	{"folder no longer exists: %s", "文件夹已不存在：%s"},
	{"reading the repository took too long", "读取仓库超时"},
	{"not in a git repository", "这个文件夹不在 git 仓库里"},
	{"%s is outside the repository", "%s 不在仓库里"},
	{"%s is outside the folder", "%s 不在这个文件夹里"},
	{"the branch has no base", "这个分支没有可对比的基准"},
	{"repository has no commits yet", "仓库还没有提交"},
	{"empty commit message", "提交说明是空的"},
	{"nothing to commit", "没有可提交的改动"},
	{"missing project or command", "缺少项目或命令"},
	{"HEAD changed", "仓库有了新的提交，请重新审查"},
	{"HEAD changed before creating PR", "创建拉取请求前仓库有了新的提交，请重新审查"},
	{"branch changed", "分支已切换，请重新审查"},
	{"branch is required", "没有选择分支"},
	{"PR title is required", "拉取请求要有标题"},
	{"gh is not available", "没有找到 gh 命令"},
	{"gh is disabled in demo mode", "演示模式不能使用 gh"},
	{"gh pr create: %s", "gh pr create：%s"},
	{"git add: %s", "git add：%s"},
	{"git commit: %s", "git commit：%s"},
	{"git push: %s", "git push：%s"},
	{"git checkout: %s", "git checkout：%s"},
	{"git restore: %s", "git restore：%s"},
	{"git rm: %s", "git rm：%s"},
	{"git clone: %s", "git clone：%s"},
	{"git worktree add: %s", "创建工作树失败：%s"},
	{"git %s: %s", "git %s：%s"},
	{"directories cannot be discarded", "不能丢弃整个文件夹"},
	{"directories cannot be selected", "不能选择文件夹"},
	{"no files selected", "没有选择文件"},
	{"not a repository file", "这不是仓库里的文件"},
	{"repository changed; review again", "仓库有变化，请重新审查"},
	{"%s changed; review again", "%s 有变化，请重新审查"},
	{"selection contains staged changes", "选中的文件有已暂存的改动"},
	{"expected regular file", "只能选择普通文件"},
	{"commit created; index changed, review staging", "已提交，但暂存区有变化，请检查暂存的文件"},
	{"commit created; git reset: %s", "已提交，但更新暂存区失败：%s"},
	{"expected branch %s", "当前应在分支 %s 上"},
	{"unsupported Git file: %s", "不支持这种 git 文件：%s"},
	// Worktrees and merges.
	{"worktree still has changes", "工作树还有未提交的改动"},
	{"worktree changed or busy", "工作树有变化或正在使用"},
	{"worktree contains local changes", "工作树里有未提交的改动"},
	{"worktree contains ignored files: %s", "工作树里有被 git 忽略的文件：%s"},
	{"unknown worktree action", "不支持这个工作树操作"},
	{"another merge is in progress", "正在进行另一个合并"},
	{"merge already started", "合并已经开始"},
	{"no merge in progress", "没有正在进行的合并"},
	{"finish or abort the merge first", "请先完成或放弃当前的合并"},
	{"file no longer conflicted", "这个文件已经没有冲突"},
	{"commit or stash changes in %s first", "请先提交或暂存 %s 里的改动"},
	{"commit %s before handoff", "切换前请先提交 %s"},
	{"destination exists: %s", "目标已存在：%s"},
	{"cannot hand off to worktree while a turn is running", "代理运行时不能切换到工作树"},
	{"cannot hand off to local while a turn is running", "代理运行时不能切换回原文件夹"},
	{"handoff diff apply failed: %s", "改动没能带过去：%s"},
	{"handoff merge failed: %s", "合并回原文件夹失败：%s"},
	{"local repository has uncommitted changes; commit or stash them before handing off from worktree", "原文件夹有未提交的改动，请先提交或暂存"},
	{"worktree must be set before the first external agent turn", "对话开始后不能再切换工作树"},
	{"invalid GitHub merge request", "合并请求无效"},
	{"cannot verify open PR for this branch and HEAD", "没有找到与当前分支和提交对应的拉取请求"},
	{"GitHub merge not confirmed: %s", "GitHub 没有确认合并：%s"},
	// Plugins, skills, hooks and servers.
	{"cwd is required for project hooks", "没有选择项目"},
	{"cwd is required for project plugin", "没有选择项目"},
	{"cwd is required for a project MCP server", "没有选择项目"},
	{"cwd is required for a project skill", "没有选择项目"},
	{"cannot determine global versta dir", "找不到 Versta 的配置文件夹"},
	{"unsupported hook event %q", "不支持 hook 事件“%s”"},
	{"unknown hook event %s", "不支持 hook 事件“%s”"},
	{"a hook needs an event and a command", "hook 要有事件和命令"},
	{"plugin source is required", "没有填写插件来源"},
	{"plugin name is required", "没有填写插件名称"},
	{"cannot determine plugins directory", "找不到插件文件夹"},
	{"invalid plugin directory", "插件文件夹无效"},
	{"plugin source is not a directory", "插件来源不是文件夹"},
	{"plugin source contains the installation folder", "插件来源包含了安装位置"},
	{"invalid plugin name %q", "插件名称“%s”无效"},
	{"git clone plugin: %s", "下载插件失败：%s"},
	{"plugin restore failed; original saved at %s", "恢复插件失败，原来的内容保存在 %s"},
	{"MCP is off", "MCP 已关闭"},
	{"no project server %q in %s", "没有项目服务器“%s”：%s"},
	{"no server %q", "没有服务器“%s”"},
	{"no MCP server %q", "没有 MCP 服务器“%s”"},
	{"user MCP config path is not set", "找不到 MCP 配置文件"},
	{"server name and command or URL are required", "服务器要有名称，以及命令或地址"},
	{"a server needs a name and a command or address", "服务器要有名称，以及命令或地址"},
	{"invalid MCP configuration file", "MCP 配置文件的格式不对"},
	{"the server needs you to sign in", "这个服务器需要登录"},
	{"sign-in to %s: %s", "登录 %s 失败：%s"},
	{"sign-in cancelled", "已取消登录"},
	{"skill name is required", "没有填写技能名称"},
	{"skill name and description are required", "技能要有名称和说明"},
	{"global skills folder is unavailable", "找不到技能文件夹"},
	{"invalid skill name", "技能名称无效"},
	{"invalid skill name %q", "技能名称“%s”无效"},
	{"no SKILL.md found in %s", "%s 里没有 SKILL.md"},
	{"invalid SKILL.md in %s: %v", "%s 里的 SKILL.md 格式不对：%s"},
	// Sessions, turns and the queue.
	{"no session %s", "没有这个会话：%s"},
	{"no session is open", "没有打开的会话"},
	{"no such request is waiting", "这个操作现在不能做，内容可能已经变化"},
	{"before must be positive and cannot be combined with after", "读取历史的范围无效"},
	{"unknown mark %q", "不支持标记“%s”"},
	{"unknown permission mode %q", "不支持权限模式“%s”"},
	{"negative concurrency limit", "同时运行的数量不能小于零"},
	{"wait for the running turn to end", "请等代理运行结束"},
	{"command already received; check its receipt", "这个操作已经发出过，结果未知，请先核对"},
	{"command ID already used for another request", "这个操作没有发出，请再试一次"},
	{"the draft was changed elsewhere and was not overwritten; copy this text, then reopen the session", "草稿已在别处更改，未覆盖。请复制当前内容后重新打开会话。"},
	{"invalid draft identity", "草稿标识无效"},
	{"Search supports at most 256 distinct keywords", "搜索最多支持 256 个不同关键词"},
	{"no pending approval %s", "这个请求已经处理过或已失效"},
	{"not a command: %v", "无法识别这个操作：%s"},
	{"unsupported method %q", "当前版本不支持这个操作：%s"},
	{"nothing to compact yet", "还没有可以压缩的内容"},
	{"stop the running turn before rewinding", "请先停止运行，再回退"},
	{"no turns to rewind", "没有可以回退的对话"},
	{"no turn %d", "没有第 %s 轮对话"},
	{"external agent session has no verifiable code snapshot for turn %d", "外部代理没有保存第 %s 轮的文件，无法回退改动"},
	{"the conversation no longer has this prompt: it was compacted since, or never reached the model", "对话里已经没有这条提问：它已被压缩，或没有送达模型"},
	{"review the current plan", "计划有更新，请重新查看"},
	{"not a pending plan", "这个计划已经处理过"},
	{"plan requires approval", "计划还没有批准"},
	{"unfinished plan", "计划还没有写完"},
	{"unknown plan action", "不支持这个计划操作"},
	{"invalid plan acceptance record", "计划验收记录无效"},
	{"plan is already accepted for this version", "当前版本的计划已验收"},
	{"workspace fingerprint failed: %v", "获取工作区快照失败：%s"},
	{"plan state unreadable: %v", "无法读取计划状态：%s"},
	{"verification check runner unavailable", "验证检查执行器不可用"},
	{"no verification command", "没有验证命令"},
	{"invalid verification command", "验证命令无效"},
	{"too many verification commands", "验证命令太多"},
	{"verification commands need the macOS sandbox", "验证命令需要 macOS 沙箱"},
	{"timed out after %s", "超过 %s 未完成"},
	{"not a failed command of this plan", "这不是计划中失败的命令"},
	{"read-only mode is not on", "未能进入只读模式"},
	{"review ended with an error: %s", "复核出错：%s"},
	{"review ended early: %s", "复核提前结束：%s"},
	{"Ogma exited during the review", "复核期间 Ogma 退出了"},
	{"the reviewer gave no verdict", "审查代理没有给出结论"},
	{"the reviewer gave an unknown verdict: %q", "审查代理的结论无法识别：%s"},
	{"the reviewer did not say what it found", "审查代理没有说明结论"},
	{"plan steps are not complete", "计划步骤尚未全部完成"},
	{"plan, workspace, or evidence changed since viewed; refresh and retry", "计划、工作区或证据已变化，请刷新后重试"},
	{"mandatory verification checks must pass before review: %s", "独立复核前必须先通过全部必验项：%s"},
	{"independent reviewer unavailable; independence cannot be verified", "独立审查代理不可用，无法确认审查独立性"},
	{"independent review failed: %v", "独立复核失败：%s"},
	{"independent review rejected (%s): %s", "独立复核被拒绝（%s）：%s"},
	{"Versta quit before the turn finished.", "Versta 在本轮结束前退出了"},
	{"Ogma exited unexpectedly before the turn finished.", "Ogma 在本轮结束前意外退出了"},
	{"review changed since viewed", "审查结果已变化，请刷新后重试"},
	{"plan, workspace, or evidence changed since viewed; refresh and re-verify", "计划、工作区或证据已变化，请刷新后重新验证"},
	{"cannot accept plan in stage %s: %s", "当前阶段（%s）无法验收计划：%s"},
	{"this version of Ogma does not give the text of a change", "当前的 Ogma 版本不能显示这个改动"},
	{"this Ogma has no plan mode", "当前的 Ogma 版本没有计划模式"},
	{"this action requires Ogma", "这个操作只有 Ogma 支持"},
	{"managed by external agent", "这一项由外部代理自己管理"},
	{"Ogma made no branch", "没能复制出新会话"},
	{"turnSeq and path are required", "没有指定文件"},
	{"turnSeq must be positive", "没有指定对话"},
	{"turn %d did not change %s", "第 %s 轮没有改动 %s"},
	{"turn %d has no such changes", "第 %s 轮没有这些改动"},
	{"the hunk is not within the turn's change", "这段改动已经变化，请重新查看"},
	{"the file changed since", "文件后来又有改动"},
	{"prompt no longer waiting", "这条消息已不在排队"},
	{"prompt already sending", "这条消息正在发送"},
	{"empty prompt", "消息是空的"},
	{"unknown queue action %q", "不支持这个排队操作：%s"},
	{"no queued prompt %s", "这条消息已不在排队"},
	{"a prompt with images waits for the next turn", "带图片的消息要等下一轮再发"},
	{"this agent takes the prompt in its next turn", "这个代理要等下一轮才能收到消息"},
	{"empty command", "命令是空的"},
	// Automations.
	{"automation %q not found", "没有这个定时任务：%s"},
	{"automation not found", "没有这个定时任务"},
	{"name and prompt required", "要填写名称和内容"},
	{"invalid automation settings", "定时任务的设置无效"},
	{"invalid schedule: %v", "时间设置无效：%s"},
	{"confirm full access before saving", "保存前需要确认完全访问"},
	{"automation is running", "定时任务正在运行"},
	{"automation changed", "定时任务有变化，请重新打开"},
	{"not due", "还没有到时间"},
	{"run already finished", "这次运行已经结束"},
	{"invalid interval %q", "间隔“%s”写得不对"},
	{"expected 5 cron fields, got %d", "cron 要有 5 段，现在是 %s 段"},
	{"no matching time within 5 years for %q", "5 年内没有符合“%s”的时间"},
	{"empty cron field", "cron 有一段是空的"},
	{"invalid step %q", "间隔“%s”写得不对"},
	{"invalid range %q", "范围“%s”写得不对"},
	{"invalid value %q", "数值“%s”写得不对"},
	// Agents.
	{"%s: ACP response timeout: context deadline exceeded", "%s 长时间没有响应，已超时"},
	{"Claude Code: no output: context deadline exceeded", "Claude Code 长时间没有响应，已超时"},
	{"%s: connection closed unexpectedly", "%s 意外退出，连接中断"},
	{"%s: connection closed before idle", "%s 没有完成就退出了，连接中断"},
	{"%s: unsupported ACP protocol version %d", "%s 使用了不支持的 ACP 版本 %s"},
	{"ACP agent disconnected", "代理意外退出，连接中断"},
	{"expected ACP v2", "这个代理不支持 ACP v2"},
	{"agent exited before accepting prompt", "代理没有收到消息就退出了"},
	{"Codex app-server disconnected", "Codex 意外退出，连接中断"},
	{"Codex turn already ended", "Codex 这一轮已经结束"},
	{"Codex has not started the turn yet", "Codex 还没有开始这一轮"},
	{"Codex: plan mode needs a model, and the thread reported none", "Codex 的计划模式需要先选择模型"},
	{"Codex: the review finished without a result", "Codex 审查结束，但没有给出结果"},
	{"Claude Code exited before finishing the turn", "Claude Code 没有完成就退出了"},
	{"Pi rejected prompt", "Pi 没有接受这条消息"},
	{"%s: no executable set", "没有设置 %s 的程序"},
	{"%s: external agent disabled", "%s 已关闭"},
	{"protected external agent disabled", "这个外部代理已关闭"},
	{"The turn ended before this call finished.", "这一步没有完成，对话已结束。"},
	{"Offline demo", "离线演示不支持这个操作"},
	{"not a web address: %q", "这不是网页地址：%s"},
	{"path outside workspace", "文件不在当前文件夹里"},
	{"invalid ACP registry", "代理目录的格式不对"},
	{"this app keeps no browser data", "没有可以清除的浏览数据"},
	{"restart is unavailable in this environment", "当前环境不能重启"},
	{"daemon control is unavailable in this environment", "当前环境不能控制后台"},
}

type errorPattern struct {
	re *regexp.Regexp
	zh string
}

var (
	verb = regexp.MustCompile(`%[sqdv]`)
	// errorCode is what a proto.Error puts before its message as an error.
	errorCode = regexp.MustCompile(`^(?:bad_request|not_found|busy|conflict|internal|unsupported|timeout|cancelled|duplicate|id_conflict|draft_conflict): `)

	errorPatterns = sync.OnceValue(func() []errorPattern {
		var out []errorPattern
		for _, w := range errorWords {
			var b strings.Builder
			b.WriteString(`(?s)^`)
			rest := w[0]
			for {
				at := verb.FindStringIndex(rest)
				if at == nil {
					break
				}
				b.WriteString(regexp.QuoteMeta(rest[:at[0]]))
				if rest[at[0]:at[1]] == "%q" {
					b.WriteString(`"(.*?)"`)
				} else {
					b.WriteString(`(.*?)`)
				}
				rest = rest[at[1]:]
			}
			b.WriteString(regexp.QuoteMeta(rest) + `$`)
			out = append(out, errorPattern{regexp.MustCompile(b.String()), w[1]})
		}
		return out
	})
)

// IsChinese tells whether the app shows Chinese.
func IsChinese() bool {
	lang := i18n.Locale()
	return lang == "" || strings.HasPrefix(lang, "zh")
}

// Error says an error of the host or the engine in the language the app
// shows; one it does not know, as what a program printed, stays as it is.
func Error(msg string) string {
	msg = errorCode.ReplaceAllString(msg, "")
	if !IsChinese() {
		return msg
	}
	if msg == "Search supports at most 256 distinct keywords" {
		return SearchTooManyTerms(256)
	}
	for _, p := range errorPatterns() {
		m := p.re.FindStringSubmatch(msg)
		if m == nil {
			continue
		}
		i := 0
		return verb.ReplaceAllStringFunc(p.zh, func(string) string {
			i++
			return Error(m[i]) // it may be an error that this one tells of
		})
	}
	return msg
}
