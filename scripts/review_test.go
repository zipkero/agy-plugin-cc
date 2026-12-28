package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const reviewInput = "## 목적\n알림을 놓치지 않게 한다.\n\n## 정한 것\n1. `retry`는 \"3번\" $HOME\n\n## 아직 정하지 않음\n- 보관 기간\n AGY_REVIEW_INPUT_END\n"

// newReviewEnv는 features/ 폴더와 feature 문서가 없는 프로젝트를 만든다.
func newReviewEnv(t *testing.T, responses ...string) *env {
	t.Helper()
	e := newEnv(t, responses...)
	if err := os.RemoveAll(filepath.Join(e.project, "features")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(e.project, "notify.go"), "package notify\n")
	e.stdin = strings.NewReader(reviewInput)
	return e
}

func (e *env) comparedProject() string {
	return "\n\n대조한 프로젝트:\n- " + filepath.ToSlash(e.project) + "\n"
}

func TestReviewWithoutFeatureDocuments(t *testing.T) {
	e := newReviewEnv(t, passResponse)
	checkOutput(t, e.run("review", e.project, "--input"), "VERDICT: PASS"+e.comparedProject())

	c := e.onlyCall()
	info := "\n## 이번 검토\n- 프로젝트 루트: " + e.project + "\n- 파일 목록: " + c.fileListPath() + "\n\n" + reviewInput
	if !strings.HasSuffix(c.AgentDefinition, info) {
		t.Errorf("agent 정의가 아래로 끝나지 않는다\n%s\n받음:\n%s", info, c.AgentDefinition)
	}
	if c.FileList != "notify.go\n" {
		t.Errorf("파일 목록 = %q", c.FileList)
	}
}

func TestReviewAgentDefinition(t *testing.T) {
	e := newReviewEnv(t, passResponse, passResponse)
	e.run("review", e.project, "--input")
	write(t, filepath.Join(e.feature, "design.md"), "# design\n")
	write(t, filepath.Join(e.feature, "spec.md"), "# spec\n")
	e.stdin = nil
	e.run("design", e.project, "f1")
	calls := e.calls()
	if len(calls) != 2 {
		t.Fatalf("agy 호출이 %d번이다", len(calls))
	}
	review, design := calls[0].AgentDefinition, calls[1].AgentDefinition

	for _, text := range []string{
		"- 서로 모순되는 결정\n", "- 빠진 경우\n", "- 지금 코드나 프로젝트 문서와 어긋나는 결정\n", "- `목적`을 이루지 못하는 결정\n",
		"거기서 관련 있는 코드와 문서를 골라 읽는다",
		"이 지적이 해결됐는지와 `바꾼 결정`에 적힌 결정이 새로 만든 문제만 본다",
		"`그대로 두기로 한 지적`: 여기 있는 문제는 다시 지적하지 않는다",
		"`질문과 답`: 답을 사용자가 정한 사실로 보고, 같은 질문을 되풀이하지 않는다",
		"`아직 정하지 않음`에 있는 항목이 정해지지 않았다는 것",
		"더 나은 대안이 있다는 것",
		"`정한 것`의 어느 결정인지 번호와 내용을 적는다",
	} {
		if !strings.Contains(review, text) {
			t.Errorf("지침에 %q가 없다", text)
		}
	}

	if strings.Contains(review, "문서와 절이나 줄") {
		t.Error("문서 검토의 위치 형식이 결정 번호를 적으라는 지시와 함께 들어 있다")
	}

	// 실행 권한과 판정의 뜻은 문서를 검토할 때와 같아야 한다.
	frontmatter := func(def string) string { return strings.Join(strings.SplitAfterN(def, "---\n", 3)[:2], "") }
	if frontmatter(review) != frontmatter(design) {
		t.Errorf("frontmatter가 문서 검토와 다르다:\n%s", frontmatter(review))
	}
	_, rules, ok := strings.Cut(design, "\n## 지킬 것\n")
	rules, _, found := strings.Cut(rules, "\n## 설계 문서에서 더 볼 것\n")
	if !ok || !found || !strings.Contains(review, "\n## 지킬 것\n"+rules+"\n## 이번 검토\n") {
		t.Error("지킬 것과 판정의 뜻이 문서 검토와 다르다")
	}
}

func TestReviewReportsFail(t *testing.T) {
	e := newReviewEnv(t, structured(map[string]any{
		"verdict": "FAIL", "findings": []any{sampleFinding(map[string]any{"location": "정한 것 1번"})},
	}))
	checkOutput(t, e.run("review", e.project, "--input"), "VERDICT: FAIL"+e.comparedProject()+
		"\n지적:\n1. 위치: 정한 것 1번\n   문제: 문제1\n   근거: 근거1\n   결과: 결과1\n   제안: 제안1\n")
}

func TestReviewReportsQuestions(t *testing.T) {
	e := newReviewEnv(t, structured(map[string]any{"verdict": "NEEDS_CLARIFICATION", "questions": []any{"질문 하나?"}}))
	checkOutput(t, e.run("review", e.project, "--input"), "VERDICT: NEEDS_CLARIFICATION\n\n질문:\n1. 질문 하나?\n")
}

func TestReviewBlocks(t *testing.T) {
	t.Run("agy 실패", func(t *testing.T) {
		e := newReviewEnv(t, `{"exit_code": 3}`, passResponse)
		checkBlocked(t, e.run("review", e.project, "--input"), "exit code 3")
		e.onlyCall()
	})
	t.Run("시간 초과", func(t *testing.T) {
		e := newReviewEnv(t, encode(hanging))
		e.tuning = &tuning{Agy: 3 * time.Second, Grace: time.Second}
		checkBlocked(t, e.run("review", e.project, "--input"), "시간 초과")
	})
	t.Run("형식이 다른 응답", func(t *testing.T) {
		e := newReviewEnv(t, `{"stdout": "좋다"}`)
		checkBlocked(t, e.run("review", e.project, "--input"), "JSON이 아니다")
	})
	t.Run("바뀐 파일", func(t *testing.T) {
		e := newReviewEnv(t, changing(passing, writes("notify.go", "package changed\n")))
		checkOutput(t, e.runChangingProject("review", e.project, "--input"), changedOutput("변경: notify.go"))
	})
	t.Run("없는 프로젝트", func(t *testing.T) {
		e := newReviewEnv(t, passResponse)
		checkBlocked(t, e.run("review", filepath.Join(e.project, "nope"), "--input"), "검토할 프로젝트 폴더가 없다")
		if n := len(e.calls()); n != 0 {
			t.Errorf("agy를 %d번 실행했다", n)
		}
	})
}

func TestReviewRejectsEmptyInput(t *testing.T) {
	e := newReviewEnv(t, passResponse)
	e.stdin = strings.NewReader(" \n")
	got := e.run("review", e.project, "--input")
	if got.exitCode != 1 || got.stdout != "" || !strings.Contains(got.stderr, "사용법:") {
		t.Errorf("exit code = %d, stdout = %q, stderr = %q", got.exitCode, got.stdout, got.stderr)
	}
	if n := len(e.calls()); n != 0 {
		t.Errorf("agy를 %d번 실행했다", n)
	}
}
