# agy-plugin-cc

Claude Code에서 Antigravity CLI(`agy`)를 불러, 다른 모델에게 **검토**와 **설명**을 받는 플러그인이다.
agy는 프로젝트 파일을 고치지 않는다.

| 하고 싶은 일 | 커맨드 |
|---|---|
| 대화에서 정한 내용을 검토받기 | `/agy:review [요청]` |
| 코드나 커밋을 설명받기 (macOS만) | `/agy:explain [대상]` |
| `spec.md` 검토받기 | `/agy:spec-review <feature-dir>` |
| `design.md` 검토받기 | `/agy:design-review <feature-dir>` |
| `implement.md` 검토받기 | `/agy:implement-review <feature-dir>` |

`agy:review 진행해줘`, `이 커밋 agy로 설명해줘`처럼 말로 요청해도 된다.

## 설치

**필요한 것**: macOS나 Windows, Claude Code, Go 1.27 이상, 로그인한 agy, git(프로젝트가 git 저장소일 때)

```bash
claude plugin marketplace add zipkero/agy-plugin-cc
claude plugin install agy@agy-plugin-cc
```

Claude Code를 다시 열고 `/agy:`를 입력했을 때 위의 커맨드 다섯 개가 보이면 된다.

<details>
<summary>업데이트, 삭제, 설치하지 않고 쓰기</summary>

**업데이트**: 실행한 뒤 Claude Code를 다시 연다.
```bash
claude plugin marketplace update agy-plugin-cc
claude plugin update agy@agy-plugin-cc
```

**삭제**
```bash
claude plugin uninstall agy@agy-plugin-cc
```

**설치하지 않고 쓰기**: 이렇게 연 Claude Code에서만 플러그인이 보인다.
```bash
git clone https://github.com/zipkero/agy-plugin-cc.git
claude --plugin-dir <받은 저장소의 경로>
```
</details>

## 사용법
모든 커맨드는 백그라운드로 돌고, 끝나면 Claude Code가 결과를 알린다.

### 대화에서 정한 내용 검토
```
/agy:review 알림 재시도 정책
/agy:review
```
정한 내용을 프로젝트의 코드와 문서에 대조한다. 요청을 비우면 가장 최근에 정한 내용을 검토한다.
feature 문서가 없는 프로젝트에서도 쓸 수 있다.

- agy는 대화 기록 대신, Claude Code가 목적, 정한 것, 아직 정하지 않은 것을 추린 글을 받는다.
- 이 글에 Claude Code의 의견은 들어가지 않으며, 검토를 시작할 때 그대로 보여 준다.

### 코드와 커밋 설명
```
/agy:explain 알림 재시도가 어떻게 동작하는지
/agy:explain HEAD~3..HEAD
/agy:explain 커밋하지 않은 변경을 Claude Opus 5.5 (High)로
/agy:explain
```
코드, 시스템, 커밋, 커밋 범위, 커밋하지 않은 변경을 설명받는다. 대상을 비우면 대화에서 다루던 것을 설명한다.

- 답한 모델의 이름과 설명 전체가 그대로 나온다.
- 모델을 말하지 않으면 agy의 기본 모델이 답한다. 쓸 수 있는 이름은 터미널에서 `agy models`로 본다.

### feature 문서 검토
```
/agy:design-review 20260101-001-notification
```
`<feature-dir>`에는 `features/` 바로 아래 폴더의 이름이나 경로를 적는다.

| 커맨드 | 검토하는 문서 | 대조하는 문서 |
|---|---|---|
| `/agy:spec-review` | `spec.md` | `spec.md`에 적힌 참고 문서 |
| `/agy:design-review` | `design.md` | `spec.md` |
| `/agy:implement-review` | `implement.md` | `spec.md`, `design.md` |

## 결과 읽기

### 검토
| 판정 | 뜻 | 다음에 할 일 |
|---|---|---|
| `PASS` | 고쳐야 할 지적이 없다. | 없음 |
| `FAIL` | 고쳐야 할 지적이 있다. | 문서 검토는 고치라고 답하면 Claude Code가 문서를 고치고 재검토한다. `/agy:review`는 지적마다 결정을 바꿀지 답하고, 바꾸면 재검토한다. |
| `NEEDS_CLARIFICATION` | 판단에 필요한 입력이 부족하다. | Claude Code가 프로젝트 문서에서(`/agy:review`는 대화에서도) 답을 찾고, 찾지 못한 것만 묻는다. 답하면 다시 검토한다. |
| `BLOCKED` | 검토를 끝내지 못했거나 판정을 믿을 수 없다. | 함께 나온 이유를 확인한다. |

- `/agy:review`는 `FAIL`이어도 프로젝트 파일을 고치지 않는다.
- 재검토할 때는 권한 설정에 따라 실행 승인을 묻는 경우가 있다.

### 설명
| 첫 줄 | 뜻 |
|---|---|
| `EXPLAIN: OK` | 설명을 받았다. 그동안 프로젝트 파일이 바뀌었으면 바뀐 파일 목록이 함께 나온다. |
| `EXPLAIN: FAILED` | 설명을 받지 못했다. 이유가 함께 나온다. |

## 문제가 생겼을 때
- **10분 안에 끝나지 않음**: agy를 끝내고 검토는 `BLOCKED`, 설명은 `EXPLAIN: FAILED`가 된다.
- **검토하는 동안 프로젝트 파일이 바뀜**: 판정을 믿을 수 없어 `BLOCKED`가 된다.
- **프로젝트 파일 확인이 한 번에 2분을 넘김**: 검토는 `BLOCKED`가 된다. 설명은 시작하기 전이면 `EXPLAIN: FAILED`가 되고, 받은 뒤면 바뀐 파일을 알 수 없다는 알림이 붙는다.
- **모르는 모델**: Claude Code가 쓸 수 있는 모델 목록을 보이고 고르게 한다.
- **`agy에 샌드박스를 벗어나게 할 수 있는 허용 규칙이 있어 실행하지 않았다`**: agy에 저장된 `command(…)`나 `write_file(…)` 허용 규칙 때문이다. agy를 열어 `/permissions`에서 이유에 적힌 규칙을 지운다.
- **Windows에서 `/agy:explain`이 실행되지 않음**: agy가 셸 명령을 샌드박스 안에서 실행하는데, Windows에서는 샌드박스가 쓰기를 막는지 확인하지 않아 지원하지 않는다.

## 현재 상태
다섯 커맨드를 모두 구현했다.
Windows의 전체 흐름은 아직 확인하지 않았다.

## 문서
- [ROADMAP.md](./ROADMAP.md): 목표와 마일스톤
- [docs/product.md](./docs/product.md): 제품 동작과 정책
- [docs/design.md](./docs/design.md): 설계 결정

## 라이선스
[MIT](./LICENSE)
