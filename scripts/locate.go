package main

import (
	"os"
	"path/filepath"
	"strings"
)

type stage struct {
	// target이 비어 있으면 문서 대신 --input으로 받은 글을 검토한다.
	target     string
	references []string
	// citesReferences는 대조할 문서를 검토할 문서에 적힌 참고 문서에서 찾는지다.
	citesReferences bool
	// prompts는 이 순서로 이어 붙일 prompts/ 안의 지침 파일 이름이다.
	prompts []string
}

var stages = map[string]stage{
	"spec":      {target: "spec.md", citesReferences: true, prompts: []string{"documents.md", "common.md", "spec.md"}},
	"design":    {target: "design.md", references: []string{"spec.md"}, prompts: []string{"documents.md", "common.md", "design.md"}},
	"implement": {target: "implement.md", references: []string{"spec.md", "design.md"}, prompts: []string{"documents.md", "common.md", "implement.md"}},
	"review":    {prompts: []string{"review.md", "common.md"}},
}

func (st stage) reviewsInput() bool {
	return st.target == ""
}

// documents의 target이 비어 있으면 문서 대신 --input으로 받은 글을 검토한다.
type documents struct {
	projectRoot string
	target      string
	references  []string
}

func documentsIn(featureDir string, st stage) documents {
	docs := documents{
		projectRoot: filepath.Dir(filepath.Dir(featureDir)),
		target:      filepath.Join(featureDir, st.target),
	}
	for _, name := range st.references {
		docs.references = append(docs.references, filepath.Join(featureDir, name))
	}
	return docs
}

func missingFiles(paths ...string) []string {
	var missing []string
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			missing = append(missing, path)
		}
	}
	return missing
}

// expectedTarget은 feature 폴더를 찾지 못했을 때, 입력이 가리킨 자리에 있어야 할 검토할 문서의 경로다.
func expectedTarget(st stage, base, featureArg string) string {
	switch {
	case filepath.IsAbs(featureArg):
		return filepath.Join(featureArg, st.target)
	case featureArg == "." || featureArg == ".." || strings.Contains(filepath.ToSlash(featureArg), "/"):
		return filepath.Join(base, featureArg, st.target)
	default:
		return filepath.Join(base, "features", featureArg, st.target)
	}
}

func findFeatureDir(base, featureArg string) (string, bool) {
	if filepath.IsAbs(featureArg) {
		dir := filepath.Clean(featureArg)
		return dir, isFeatureDir(dir)
	}
	for dir := base; ; dir = filepath.Dir(dir) {
		for _, candidate := range []string{
			filepath.Join(dir, featureArg),
			filepath.Join(dir, "features", featureArg),
		} {
			if isFeatureDir(candidate) {
				return candidate, true
			}
		}
		if dir == filepath.Dir(dir) {
			return "", false
		}
	}
}

func isFeatureDir(path string) bool {
	if filepath.Base(filepath.Dir(path)) != "features" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
