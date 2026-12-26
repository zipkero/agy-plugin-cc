package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func contextSpec(lines ...string) string {
	return "# f1 명세\n\n## 1. 범위\n- 입력 맥락\n" + strings.Join(lines, "\n") + "\n\n## 2. 목표\n"
}

func TestReferenceMentions(t *testing.T) {
	for _, tc := range []struct {
		name, spec string
		want       []mention
		hasLine    bool
	}{
		{"백틱 값과 링크를 적힌 순서로", contextSpec("  - 참고: [a](x/a.md), `b.md`, [`c`](c.md \"제목\"), [d](<d e.md>)"),
			[]mention{{"x/a.md", true}, {"b.md", false}, {"c.md", true}, {"d e.md", true}}, true},
		{"링크 글자 안의 백틱 값", contextSpec("  - 참고: `a.md` [`b.md`](x/b.md) `c.md`, [글 [1] `d.md` \\] `e`](d.md), [![`f`](f.png) `g`](g.md)"),
			[]mention{{"a.md", false}, {"x/b.md", true}, {"c.md", false}, {"d.md", true}, {"f.png", true}, {"g.md", true}}, true},
		{"링크가 아닌 대괄호 안의 백틱 값", contextSpec("  - 참고: [`a.md`], [`b.md`] (설명), [1] `c.md`](d.md)"),
			[]mention{{"a.md", false}, {"b.md", false}, {"c.md", false}, {"d.md", true}}, true},
		{"하위 줄까지", contextSpec("  - 참고한 문서", "    - `a.md`", "", "      - `b.md`", "\t- `c.md`", "  - 다른 항목 `d.md`"),
			[]mention{{"a.md", false}, {"b.md", false}, {"c.md", false}}, true},
		{"참고가 든 줄이 여럿", contextSpec("  - 참고 `a.md`", "  - 다른 `b.md`", "  - 근거", "    - 참고 `c.md`", "    - `d.md`"),
			[]mention{{"a.md", false}, {"c.md", false}}, true},
		{"입력 맥락 줄에 바로 적음", "## 1. 범위\n- 입력 맥락: `a.md`를 참고했다.\n- 용어 `b.md`\n",
			[]mention{{"a.md", false}}, true},
		{"입력 맥락 항목이 여럿", "## 1. 범위\r\n- 입력 맥락: `a.md`\r\n- **입력 맥락**: 참고 `b.md`\r\n",
			[]mention{{"b.md", false}}, true},
		{"입력 맥락 밖의 참고", "## 1. 범위\n- 참고 `a.md`\n- 입력 맥락\n  - `b.md`\n- 용어\n  - 참고 문서: 입력 맥락에서 `c.md`\n", nil, false},
		{"다른 절의 입력 맥락", "## 1. 범위\n- 대상\n\n## 2. 목표\n- 입력 맥락\n  - 참고 `a.md`\n\n## 10. 끝\n- 입력 맥락\n  - 참고 `b.md`\n", nil, false},
		{"참고 줄에 값이 없음", contextSpec("  - 참고한 문서는 없다"), nil, true},
		{"백틱 안의 링크 모양과 겹백틱", contextSpec("  - 참고 `[a](b.md)`, ``c`d.md``, 짝 없는 ` 표시"),
			[]mention{{"[a](b.md)", false}, {"c`d.md", false}}, true},
		{"코드 블록 안의 제목", contextSpec("  - 참고", "    ```", "## 2. 예시", "    `x.md`", "    ```", "    - `a.md`"),
			[]mention{{"a.md", false}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, hasLine := referenceMentions(tc.spec)
			if !slices.Equal(got, tc.want) || hasLine != tc.hasLine {
				t.Errorf("받음 %v %v, 기대 %v %v", got, hasLine, tc.want, tc.hasLine)
			}
		})
	}
}

func TestReferencesCitedIn(t *testing.T) {
	root := filepath.Join(t.TempDir(), "내 project")
	specDir := filepath.Join(root, "features", "f1")
	kinds := map[string]pathKind{
		"docs/design.md": kindFile, "openapi.yaml": kindFile, "Makefile": kindFile, "my doc.md": kindFile,
		"features/f1/local.md": kindFile, "features/f1/spec.md": kindTarget,
		"docs/C#/a.md": kindFile, "docs/C": kindDir,
		"docs": kindDir, "v1.d": kindDir,
	}
	kindOf := func(path string) pathKind {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		return kinds[filepath.ToSlash(rel)]
	}
	rootSlash := filepath.ToSlash(root)

	// 결과의 경로는 프로젝트 루트 기준이고, 셋이 모두 비면 값이 결과에서 빠져야 한다.
	for _, tc := range []struct{ line, found, missing, unchecked string }{
		{line: "`docs/design.md`", found: "docs/design.md"},
		{line: "`docs\\design.md:12`", found: "docs/design.md"},
		{line: "`" + rootSlash + "/docs/design.md`", found: "docs/design.md"},
		{line: "`docs/C#/a.md`", found: "docs/C#/a.md"},
		{line: "`docs\\C#\\a.md:12`", found: "docs/C#/a.md"},
		{line: "[`design.md`](../../docs/design.md)", found: "docs/design.md"},
		{line: "`openapi.yaml`", found: "openapi.yaml"},
		{line: "`Makefile`", found: "Makefile"},
		{line: "`my doc.md`", found: "my doc.md"},
		{line: "[a](../../docs/design.md#절)", found: "docs/design.md"},
		{line: "[a](..\\..\\docs\\design.md:3#L3)", found: "docs/design.md"},
		{line: "[a](../../my%20doc.md)", found: "my doc.md"},
		{line: "[a](local.md)", found: "features/f1/local.md"},
		{line: "`docs/design.md`, `./docs/design.md`", found: "docs/design.md"},

		{line: "`features/f1/spec.md`"},
		{line: "[a](spec.md)"},
		{line: "[a](#절)"},

		{line: "`~/notes/a.md`", unchecked: "~/notes/a.md"},
		{line: "[a](https://example.com/a.md#b)", unchecked: "https://example.com/a.md#b"},
		{line: "`../other/a.md`", unchecked: "../other/a.md"},
		{line: "`/agy:spec-review`", unchecked: "/agy:spec-review"},
		{line: "`docs`", unchecked: "docs"},
		{line: "`v1.d`", unchecked: "v1.d"},
		{line: "`none/`", unchecked: "none/"},
		{line: "`features/<name>/spec.md`", unchecked: "features/<name>/spec.md"},
		{line: "`git show a/b.md`", unchecked: "git show a/b.md"},
		{line: "`docs/*.md`", unchecked: "docs/*.md"},
		{line: "[a](none.md?x=1)", unchecked: "none.md?x=1"},
		{line: "`" + rootSlash + "/none/<name>.md`", unchecked: rootSlash + "/none/<name>.md"},

		{line: "`docs/none.md:3`", missing: "docs/none.md"},
		{line: "[`design.md`](../../docs/none.md)", missing: "docs/none.md"},
		{line: "`docs/C#/none.md`", missing: "docs/C#/none.md"},
		{line: "`docs/none`", missing: "docs/none"},
		{line: "`none.yaml`", missing: "none.yaml"},
		{line: "`" + rootSlash + "/docs/none.md`", missing: "docs/none.md"},
		{line: "[a](none)", missing: "features/f1/none"},
		{line: "[a](design.md)", missing: "features/f1/design.md"},

		{line: "`llm`", unchecked: "llm"},
		{line: "`os.Exit`", unchecked: "os.Exit"},
		{line: "`v1.2`", unchecked: "v1.2"},
	} {
		t.Run(tc.line, func(t *testing.T) {
			got := referencesCitedIn(contextSpec("  - 참고: "+tc.line), root, specDir, kindOf)
			paths := func(rel string) []string {
				if rel == "" {
					return nil
				}
				return []string{filepath.Join(root, rel)}
			}
			if !slices.Equal(got.found, paths(tc.found)) || !slices.Equal(got.missing, paths(tc.missing)) {
				t.Errorf("found = %q, missing = %q", got.found, got.missing)
			}
			if strings.Join(got.unchecked, "|") != tc.unchecked {
				t.Errorf("unchecked = %q, 기대 %q", got.unchecked, tc.unchecked)
			}
			if got.noneFound() != (tc.found == "") {
				t.Errorf("noneFound = %v", got.noneFound())
			}
		})
	}
}

const noReferenceNotice = "\n알림:\n- `spec.md`의 입력 맥락에 `참고`가 든 줄이 있지만 참고 문서를 하나도 찾지 못했다\n"

func newSpecEnv(t *testing.T, referenceLine string, responses ...string) (e *env, specPath string) {
	t.Helper()
	e = newEnv(t, responses...)
	specPath = filepath.Join(e.feature, "spec.md")
	write(t, specPath, contextSpec(referenceLine))
	write(t, filepath.Join(e.project, "docs", "design.md"), "# 설계\n")
	write(t, filepath.Join(e.project, "openapi.yaml"), "openapi: 3.1.0\n")
	write(t, filepath.Join(e.project, "Makefile"), "all:\n")
	return e, specPath
}

func TestSpecPassesCitedReferences(t *testing.T) {
	e, specPath := newSpecEnv(t, "  - 참고: `docs/design.md`, `openapi.yaml`, `Makefile`, `features/f1/spec.md`, `docs`, `os.Exit`", passResponse)
	refs := []string{
		filepath.Join(e.project, "docs", "design.md"), filepath.Join(e.project, "openapi.yaml"), filepath.Join(e.project, "Makefile"),
	}
	checkOutput(t, e.run("spec", e.project, "f1"), passOutput(specPath, refs...)+"\n대조하지 않은 값:\n- docs\n- os.Exit\n")

	info := "- 검토할 문서: " + specPath + "\n- 대조할 문서:\n  - " + strings.Join(refs, "\n  - ") + "\n"
	checkDefinitionEnd(t, e.onlyCall(), info)
}

func TestSpecWithoutReferenceLine(t *testing.T) {
	e, specPath := newSpecEnv(t, "  - 근거: `docs/design.md`, `docs/none.md`", passResponse)
	checkOutput(t, e.run("spec", e.project, "f1"), passOutput(specPath, "없음"))
	checkDefinitionEnd(t, e.onlyCall(), "- 대조할 문서: 없음\n")
}

func TestSpecReportsNoReferenceFound(t *testing.T) {
	const line = "  - 참고: `os.Exit`"
	const unchecked = "\n대조하지 않은 값:\n- os.Exit\n"
	t.Run("PASS", func(t *testing.T) {
		e, specPath := newSpecEnv(t, line, passResponse)
		checkOutput(t, e.run("spec", e.project, "f1"), passOutput(specPath, "없음")+unchecked+noReferenceNotice)
	})
	t.Run("FAIL", func(t *testing.T) {
		e, specPath := newSpecEnv(t, line, structured(map[string]any{"verdict": "FAIL", "findings": []any{sampleFinding(nil)}}))
		docs := strings.Replace(passOutput(specPath, "없음"), "PASS", "FAIL", 1)
		checkOutput(t, e.run("spec", e.project, "f1"), docs+unchecked+noReferenceNotice+
			"\n지적:\n1. 위치: design.md §1\n   문제: 문제1\n   근거: 근거1\n   결과: 결과1\n   제안: 제안1\n")
	})
	t.Run("BLOCKED", func(t *testing.T) {
		e, _ := newSpecEnv(t, line, structured(map[string]any{"verdict": "BLOCKED", "reason": "권한이 없다"}))
		checkOutput(t, e.run("spec", e.project, "f1"), "VERDICT: BLOCKED\n\n이유:\n- 권한이 없다\n"+noReferenceNotice)
	})
	t.Run("agy 실패", func(t *testing.T) {
		e, _ := newSpecEnv(t, line, `{"exit_code": 3}`)
		checkOutput(t, e.run("spec", e.project, "f1"), "VERDICT: BLOCKED\n\n이유:\n- agy가 exit code 3로 끝났다\n"+noReferenceNotice)
	})
	t.Run("NEEDS_CLARIFICATION", func(t *testing.T) {
		e, _ := newSpecEnv(t, line, structured(map[string]any{"verdict": "NEEDS_CLARIFICATION", "questions": []any{"질문?"}}))
		checkOutput(t, e.run("spec", e.project, "f1"), "VERDICT: NEEDS_CLARIFICATION\n\n질문:\n1. 질문?\n")
	})
}

func TestSpecBlocksOnMissingReference(t *testing.T) {
	for _, tc := range []struct{ name, line, notice string }{
		{"찾은 참고 문서도 있음", "  - 참고: `docs/design.md`, `docs/none.md`", ""},
		{"찾은 참고 문서가 없음", "  - 참고: `docs/none.md`", noReferenceNotice},
		{"프로젝트 루트 안의 절대 경로", "  - 참고: `<project>/docs/none.md`", noReferenceNotice},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, specPath := newSpecEnv(t, "", passResponse)
			write(t, specPath, contextSpec(strings.Replace(tc.line, "<project>", e.project, 1)))
			checkOutput(t, e.run("spec", e.project, "f1"),
				"VERDICT: BLOCKED\n\n이유:\n- `spec.md`에 적힌 참고 문서가 없다\n\n없는 문서:\n- "+
					filepath.ToSlash(e.project)+"/docs/none.md\n"+tc.notice)
			if n := len(e.calls()); n != 0 {
				t.Errorf("agy를 %d번 실행했다", n)
			}
		})
	}
}

func TestSpecMissingTarget(t *testing.T) {
	e := newEnv(t, passResponse)
	path := filepath.Join(e.feature, "spec.md")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	checkOutput(t, e.run("spec", e.project, "f1"),
		"VERDICT: BLOCKED\n\n이유:\n- 검토에 필요한 문서가 없다\n\n없는 문서:\n- "+filepath.ToSlash(path)+"\n")
	if n := len(e.calls()); n != 0 {
		t.Errorf("agy를 %d번 실행했다", n)
	}
}
