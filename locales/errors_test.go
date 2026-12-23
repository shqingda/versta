package locales

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"
)

func inLanguage(t *testing.T, lang string) {
	i18n.SetLocaleFunc(func() string { return lang })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return "" }) })
}

func TestError(t *testing.T) {
	inLanguage(t, "zh-Hans")
	for in, want := range map[string]string{
		"HEAD changed":                                                                                "仓库有了新的提交，请重新审查",
		"conflict: a.txt changed; review again":                                                       "a.txt 有变化，请重新审查",
		"invalid schedule: invalid step \"*/0\"":                                                      "时间设置无效：间隔“*/0”写得不对",
		"git commit: hook said\nno":                                                                   "git commit：hook said\nno",
		"something else: 1":                                                                           "something else: 1",
		"turn 3 did not change a b.txt":                                                               "第 3 轮没有改动 a b.txt",
		"bad_request: Search supports at most 256 distinct keywords":                                  "搜索最多支持 256 个不同关键词",
		"bad_request: invalid draft identity":                                                         "草稿标识无效",
		"bad_request: invalid plan acceptance record":                                                 "计划验收记录无效",
		"conflict: plan is already accepted for this version":                                         "当前版本的计划已验收",
		"conflict: workspace fingerprint failed: permission denied":                                   "获取工作区快照失败：permission denied",
		"conflict: plan state unreadable: corrupt json":                                               "无法读取计划状态：corrupt json",
		"conflict: verification check runner unavailable":                                             "验证检查执行器不可用",
		"conflict: plan steps are not complete":                                                       "计划步骤尚未全部完成",
		"conflict: plan, workspace, or evidence changed since viewed; refresh and retry":              "计划、工作区或证据已变化，请刷新后重试",
		"conflict: mandatory verification checks must pass before review: check-1 failed":             "独立复核前必须先通过全部必验项：check-1 failed",
		"conflict: independent reviewer unavailable; independence cannot be verified":                 "独立审查代理不可用，无法确认审查独立性",
		"conflict: independent review failed: timeout":                                                "独立复核失败：timeout",
		"conflict: independent review rejected (self_review_rejected): executor cannot review itself": "独立复核被拒绝（self_review_rejected）：executor cannot review itself",
		"conflict: plan, workspace, or evidence changed since viewed; refresh and re-verify":          "计划、工作区或证据已变化，请刷新后重新验证",
		"conflict: cannot accept plan in stage blocked: [review_stale] review expired: re-run":        "当前阶段（blocked）无法验收计划：[review_stale] review expired: re-run",
		"conflict: review changed since viewed":                                                       "审查结果已变化，请刷新后重试",
		"Versta quit before the turn finished.":                                                       "Versta 在本轮结束前退出了",
		"Ogma exited unexpectedly before the turn finished.":                                          "Ogma 在本轮结束前意外退出了",
	} {
		if got := Error(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	inLanguage(t, "en")
	if got := Error("conflict: HEAD changed"); got != "HEAD changed" {
		t.Errorf("in English: %q", got)
	}
	if got := Error("bad_request: Search supports at most 256 distinct keywords"); got != "Search supports at most 256 distinct keywords" {
		t.Errorf("in English search limit: %q", got)
	}
}

// Every error that the host and the engine answer a request with is said in
// Chinese too.
func TestErrorsHaveWords(t *testing.T) {
	known := map[string]bool{}
	for _, w := range errorWords {
		if known[w[0]] {
			t.Errorf("%q is there twice", w[0])
		}
		known[w[0]] = true
		if len(verb.FindAllString(w[0], -1)) != len(verb.FindAllString(w[1], -1)) && strings.Contains(w[1], "%") {
			t.Errorf("%q and %q take other values", w[0], w[1])
		}
	}
	// What a program said, or a file's name and what is wrong with it.
	for _, s := range []string{"%s", "%v", "%s: %v"} {
		known[s] = true
	}
	for _, dir := range []string{"../host", "../ogma"} {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) < 2 {
					return true
				}
				fn, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || fn.Sel.Name != "Errorf" {
					return true
				}
				if x, ok := fn.X.(*ast.Ident); !ok || x.Name != "proto" {
					return true
				}
				lit, ok := call.Args[1].(*ast.BasicLit)
				if !ok {
					return true
				}
				if s, _ := strconv.Unquote(lit.Value); !known[s] {
					t.Errorf("%s: %q has no Chinese words in errorWords", fset.Position(lit.Pos()), s)
				}
				return true
			})
			return nil
		})
	}
}

// Every message is shown somewhere: one that nothing asks for still ships.
func TestMessagesAreUsed(t *testing.T) {
	raw, err := os.ReadFile("en.json")
	if err != nil {
		t.Fatal(err)
	}
	var messages map[string]any
	if err := json.Unmarshal(raw, &messages); err != nil {
		t.Fatal(err)
	}
	word := regexp.MustCompile(`\w+`)
	used := map[string]bool{}
	for _, dir := range []string{"../client", "../cmd", "../host", "../ogma", "../view", "../web/src", "."} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			switch filepath.Base(path) {
			case "catalog_gen.go", "locales.ts", "mygo.ts": // these name them all
				return nil
			}
			switch filepath.Ext(path) {
			case ".go", ".ts", ".tsx":
				b, err := os.ReadFile(path)
				for _, w := range word.FindAll(b, -1) {
					used[string(w)] = true
				}
				return err
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for key := range messages {
		if key != "@@locale" && !used[key] && !used[strings.ToUpper(key[:1])+key[1:]] {
			t.Errorf("nothing shows %q", key)
		}
	}
}
