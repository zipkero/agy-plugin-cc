// Command scripts는 agy로 feature 문서나 대화에서 정한 내용을 검토하거나 코드와 커밋을 설명받아 결과를 stdout에 출력한다.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

const usage = `사용법: go run -C <플러그인>/scripts . <spec|design|implement> <기준 폴더의 절대 경로> <feature-dir> [--input]
        go run -C <플러그인>/scripts . review <프로젝트 루트의 절대 경로> --input
        go run -C <플러그인>/scripts . explain <프로젝트 루트의 절대 경로> --input
  --input: 직전 지적이나 질문의 답처럼 검토에 더 넘길 글을 stdin에서 읽는다. review에서는 검토할 내용도 여기서 읽는다.
           explain에서는 첫 줄에 "MODEL: <모델 이름이나 빈칸>", 둘째 줄부터 설명할 대상을 읽는다.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run은 VERDICT 줄을 출력했으면 판정과 관계없이 0을, EXPLAIN 줄을 출력했으면 설명을 받았는지와 관계없이 0을, 그 밖에는 1을 돌려준다.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "explain" {
		return runExplain(args[1:], stdin, stdout, stderr)
	}
	// 끝나지 않는 stdin을 읽는 동안에도 종료 신호로 바로 끝나도록, 신호를 받기 전에 읽는다.
	req, err := parseRequest(args, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n%s", err, usage)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	res := review(ctx, req, stderr)
	if ctx.Err() != nil {
		// 중단된 검토에서 나온 판정은 믿을 수 없으므로 VERDICT 줄을 내지 않는다.
		fmt.Fprintln(stderr, "중단돼 검토를 끝내지 못했다")
		return 1
	}
	if _, err := io.WriteString(stdout, res.render()); err != nil {
		fmt.Fprintf(stderr, "결과를 출력하지 못했다: %v\n", err)
		return 1
	}
	return 0
}

func runExplain(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var res explanation
	if explainUnsupported != "" {
		res.failure = explainUnsupported
	} else {
		req, err := parseExplainRequest(args, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "%v\n%s", err, usage)
			return 1
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		res = explain(ctx, req, stderr)
		if ctx.Err() != nil {
			fmt.Fprintln(stderr, "중단돼 설명을 끝내지 못했다")
			return 1
		}
	}
	if _, err := io.WriteString(stdout, res.render()); err != nil {
		fmt.Fprintf(stderr, "결과를 출력하지 못했다: %v\n", err)
		return 1
	}
	return 0
}

// request는 래퍼가 받은 검토 요청이다.
type request struct {
	stage stage
	base  string
	// featureArg는 문서를 검토하는 단계에만 있다.
	featureArg string
	// input은 agent 정의 끝에 그대로 붙일 글이다. --input이 없으면 비어 있다.
	input string
}

func parseRequest(args []string, stdin io.Reader) (request, error) {
	withInput := len(args) > 0 && args[len(args)-1] == "--input"
	if withInput {
		args = args[:len(args)-1]
	}
	if len(args) == 0 {
		return request{}, fmt.Errorf("인자가 없다")
	}
	st, ok := stages[args[0]]
	if !ok {
		return request{}, fmt.Errorf("모르는 단계다: %q", args[0])
	}
	want := 3
	if st.reviewsInput() {
		want = 2
	}
	if len(args) != want {
		return request{}, fmt.Errorf("--input을 뺀 인자는 %d개여야 하는데 %d개를 받았다", want, len(args))
	}
	if st.reviewsInput() && !withInput {
		return request{}, fmt.Errorf("검토할 내용을 읽을 --input이 없다")
	}
	// go run -C가 작업 폴더를 scripts/로 바꾸므로, 상대 경로를 받으면 사용자가 뜻한 폴더가 아닌 곳을 가리킨다.
	if !filepath.IsAbs(args[1]) {
		return request{}, fmt.Errorf("기준 폴더는 절대 경로여야 한다: %q", args[1])
	}
	req := request{stage: st, base: filepath.Clean(args[1])}
	if !st.reviewsInput() {
		if args[2] == "" {
			return request{}, fmt.Errorf("feature-dir이 비었다")
		}
		req.featureArg = args[2]
	}
	if !withInput {
		return req, nil
	}
	input, err := io.ReadAll(stdin)
	if err != nil {
		return request{}, fmt.Errorf("stdin을 읽지 못했다: %w", err)
	}
	req.input = string(input)
	if strings.TrimSpace(req.input) == "" {
		return request{}, fmt.Errorf("--input을 줬는데 stdin에 내용이 없다")
	}
	return req, nil
}

func review(ctx context.Context, req request, stderr io.Writer) result {
	st, base, featureArg := req.stage, req.base, req.featureArg
	if st.reviewsInput() {
		// 없는 폴더의 스냅샷은 오류 없이 비어 있어서, 확인하지 않으면 대조할 것 없이 검토한다.
		if info, err := os.Stat(base); err != nil || !info.IsDir() {
			return blocked(fmt.Sprintf("검토할 프로젝트 폴더가 없다: `%s`", base))
		}
		return reviewDocuments(ctx, st, documents{projectRoot: base}, req.input, stderr)
	}
	featureDir, ok := findFeatureDir(base, featureArg)
	if !ok {
		return result{
			verdict: verdictBlocked,
			reasons: []string{fmt.Sprintf("`features/` 바로 아래에서 feature 폴더를 찾지 못했다: `%s`", featureArg)},
			missing: missingFiles(expectedTarget(st, base, featureArg)),
		}
	}
	docs := documentsIn(featureDir, st)
	if missing := missingFiles(append([]string{docs.target}, docs.references...)...); len(missing) > 0 {
		return result{
			verdict: verdictBlocked,
			reasons: []string{"검토에 필요한 문서가 없다"},
			missing: missing,
		}
	}
	if !st.citesReferences {
		return reviewDocuments(ctx, st, docs, req.input, stderr)
	}

	spec, err := os.ReadFile(docs.target)
	if err != nil {
		return blocked(fmt.Sprintf("검토할 문서를 읽지 못했다: %v", err))
	}
	cited := referencesCitedIn(string(spec), docs.projectRoot, featureDir, kindOnDisk(docs.target))
	var res result
	if len(cited.missing) > 0 {
		res = blocked("`spec.md`에 적힌 참고 문서가 없다")
		res.missing = cited.missing
	} else {
		docs.references = cited.found
		res = reviewDocuments(ctx, st, docs, req.input, stderr)
	}
	res.unchecked = cited.unchecked
	res.noReferenceFound = cited.noneFound()
	return res
}

// reviewDocuments는 정해진 문서나 input으로 agy를 한 번 실행하고 판정을 정한다.
func reviewDocuments(ctx context.Context, st stage, docs documents, input string, stderr io.Writer) result {
	var proj project
	before, err := withinSnapshotLimit(ctx, func(ctx context.Context) (snapshot, error) {
		proj = openProject(ctx, docs.projectRoot)
		return proj.snapshot(ctx)
	})
	if err != nil {
		return blocked(fmt.Sprintf("검토 전 프로젝트 파일의 상태를 확인하지 못했다: %v", err))
	}

	runDir, err := os.MkdirTemp("", "agy-plugin-cc-")
	if err != nil {
		return blocked(fmt.Sprintf("임시 실행 폴더를 만들지 못했다: %v", err))
	}
	defer func() {
		if err := os.RemoveAll(runDir); err != nil {
			fmt.Fprintf(stderr, "임시 실행 폴더를 지우지 못했다: %s: %v\n", runDir, err)
		}
	}()

	schemaPath, err := writeRunFiles(runDir, st, docs, input, before.paths())
	if err != nil {
		return blocked(fmt.Sprintf("임시 실행 폴더에 파일을 쓰지 못했다: %v", err))
	}

	subject := docs.target
	if subject == "" {
		subject = "넘겨받은 내용의"
	}
	fmt.Fprintf(stderr, "agy로 %s 검토를 시작한다\n", subject)
	res := judge(runAgy(ctx, runDir, schemaPath, docs.projectRoot))
	after, err := withinSnapshotLimit(ctx, proj.snapshot)
	if err != nil {
		res = res.blockedBy(fmt.Sprintf("검토 뒤 프로젝트 파일의 상태를 확인하지 못해 바뀐 파일이 있는지 알 수 없다: %v", err))
	} else if changes := changesBetween(before, after); len(changes) > 0 {
		res = res.blockedBy("검토하는 동안 프로젝트 파일이 바뀌었다")
		res.changes = changes
	}
	res.projectRoot = docs.projectRoot
	res.target = docs.target
	res.references = docs.references
	return res
}
