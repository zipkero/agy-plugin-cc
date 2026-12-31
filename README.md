# agy-plugin-cc

## 개요
Claude Code 안에서 Antigravity CLI(`agy -p`)를 불러 SDD(Spec-Driven Development) 문서와 대화에서 정한 내용을 읽기 전용으로 검토하고, 코드와 커밋을 agy에게 설명받는 플러그인이다.
Claude Code의 `doc-reviewer` agent가 하던 `spec.md`·`design.md`·`implement.md` 검토를 agy에 맡기거나, 문서로 옮기기 전의 결정을 agy로 검토받거나, 다른 모델의 설명을 듣고 싶은 사용자를 위한 것이다.

## 필요한 것
- macOS나 Windows(`/agy:explain`은 macOS만)
- Claude Code
- Go 1.27 이상
- 로그인한 agy
- 대상 프로젝트가 git 저장소면 git

## 불러오기

### 설치해서 쓰기
터미널에서 실행하고, 열려 있던 Claude Code는 다시 연다.
```
claude plugin marketplace add zipkero/agy-plugin-cc
claude plugin install agy@agy-plugin-cc
```

새 버전으로 바꿀 때는 아래를 실행하고 Claude Code를 다시 연다.
```
claude plugin marketplace update agy-plugin-cc
claude plugin update agy@agy-plugin-cc
```

지울 때는 아래를 실행한다.
```
claude plugin uninstall agy@agy-plugin-cc
```

### 설치하지 않고 쓰기
저장소를 받고, 그 경로를 주어 Claude Code를 연다.
플러그인은 이렇게 연 Claude Code에서만 보인다.
```
git clone https://github.com/zipkero/agy-plugin-cc.git
claude --plugin-dir <받은 저장소의 경로>
```

### 확인하기
Claude Code에서 `/agy:`를 입력했을 때 아래 커맨드 다섯 개가 보이면 된다.

## 사용법
커맨드를 직접 입력하거나, `agy:review 진행해줘`, `이 설계 agy로 검토해줘`, `이 커밋 agy로 설명해줘`처럼 말로 요청한다.

### feature 문서 검토
| 커맨드 | 검토하는 문서 | 대조하는 문서 |
|---|---|---|
| `/agy:spec-review <feature-dir>` | `spec.md` | `spec.md`에 적힌 참고 문서 |
| `/agy:design-review <feature-dir>` | `design.md` | `spec.md` |
| `/agy:implement-review <feature-dir>` | `implement.md` | `spec.md`, `design.md` |

`<feature-dir>`에는 `features/` 바로 아래 폴더의 이름이나 경로를 적는다.

### 대화에서 정한 내용 검토
`/agy:review [요청]`은 Claude Code 대화에서 정한 내용을 프로젝트의 코드와 문서에 대조해 검토한다.
feature 문서가 없는 프로젝트에서도 쓴다.
```
/agy:review 알림 재시도 정책
/agy:review
```
- 요청에는 대화에서 검토받을 내용을 적고, 비우면 가장 최근에 정한 내용을 검토한다.
- agy는 대화 기록 대신, Claude Code가 목적, 정한 것, 아직 정하지 않은 것을 추린 글을 받는다.
  이 글에 Claude Code의 의견은 넣지 않으며, 검토를 시작할 때 그대로 보여 준다.
- `FAIL`이면 지적마다 결정을 바꿀지 그대로 둘지 답한다.
  결정을 바꾸면 재검토하며, 프로젝트 파일은 고치지 않는다.

### 판정
검토는 백그라운드로 돌고, 끝나면 Claude Code가 판정을 알린다.
- `PASS`: 고쳐야 할 지적이 없다.
- `FAIL`: 고쳐야 할 지적이 있다.
  문서 검토에서 고치라고 답하면 Claude Code가 문서를 고치고 재검토한다.
- `NEEDS_CLARIFICATION`: 판단에 필요한 입력이 부족하다.
  Claude Code가 프로젝트 문서에서(`/agy:review`는 대화에서도) 답을 찾고, 찾지 못한 것은 사용자에게 물은 뒤 다시 검토한다.
- `BLOCKED`: 검토를 끝내지 못했거나 판정을 믿을 수 없다.
  검토하는 동안 프로젝트 파일이 바뀌거나, agy가 10분 안에 끝나지 않거나, 프로젝트 파일을 확인하는 일이 한 번에 2분을 넘긴 경우도 여기에 든다.

재검토하거나 답을 넣어 다시 검토할 때는 권한 설정에 따라 실행 승인을 묻는 경우가 있다.

### 코드와 커밋 설명
`/agy:explain [대상]`은 코드, 시스템, 커밋, 커밋 범위, 커밋하지 않은 변경을 agy에게 설명받는다.
```
/agy:explain 알림 재시도가 어떻게 동작하는지
/agy:explain HEAD~3..HEAD
/agy:explain 커밋하지 않은 변경을 Claude Opus 5.5 (High)로
/agy:explain
```
- 대상을 비우면 대화에서 다루던 것을 설명한다.
- 모델을 말하지 않으면 agy의 기본 모델이 답한다.
  모델 이름은 터미널에서 `agy models`로 볼 수 있고, 모르는 이름이면 Claude Code가 목록을 보이고 고르게 한다.
- 설명은 백그라운드로 받고, 끝나면 `EXPLAIN: OK`와 답한 모델, 설명 전체가 나온다.
  10분 안에 끝나지 않거나 agy가 설명 없이 끝나면 `EXPLAIN: FAILED`와 이유가 나온다.
- 설명하는 동안 프로젝트 파일이 바뀌면 바뀐 파일 목록이 함께 나온다.
- agy는 저장소를 읽으려고 셸 명령을 샌드박스 안에서 실행하며, 샌드박스는 프로젝트에 쓰는 것을 막는다.
  Windows에서는 샌드박스가 쓰기를 막는지 확인하지 않아 agy를 실행하지 않는다.

`agy에 샌드박스를 벗어나게 할 수 있는 허용 규칙이 있어 실행하지 않았다`고 나오면, agy에 저장된 `command(…)`나 `write_file(…)` 허용 규칙 때문이다.
agy를 열어 `/permissions`에서 이유에 적힌 규칙을 지우면 풀린다.

## 현재 상태
네 커맨드로 검토하고, 문서나 결정을 고친 뒤 재검토하거나 질문에 답해 다시 검토하는 것과, macOS에서 `/agy:explain`으로 설명받는 것까지 구현했다.
Windows의 전체 흐름은 아직 확인하지 않았다.

## 문서
- [ROADMAP.md](./ROADMAP.md)
- [docs/product.md](./docs/product.md)
- [docs/design.md](./docs/design.md)

## 라이선스
[MIT](./LICENSE)
