# agy-plugin-cc

## 개요
Claude Code 안에서 Antigravity CLI(`agy -p`)를 불러 SDD(Spec-Driven Development) 문서를 읽기 전용으로 검토하는 플러그인이다.
Claude Code의 `doc-reviewer` agent가 하던 `spec.md`·`design.md`·`implement.md` 검토를 agy에 맡기려는 사용자를 위한 것이다.

## 필요한 것
- macOS나 Windows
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
Claude Code에서 `/agy:`를 입력했을 때 아래 커맨드 세 개가 보이면 된다.

## 사용법
| 커맨드 | 검토하는 문서 | 대조하는 문서 |
|---|---|---|
| `/agy:spec-review <feature-dir>` | `spec.md` | `spec.md`에 적힌 참고 문서 |
| `/agy:design-review <feature-dir>` | `design.md` | `spec.md` |
| `/agy:implement-review <feature-dir>` | `implement.md` | `spec.md`, `design.md` |

`<feature-dir>`에는 `features/` 바로 아래 폴더의 이름이나 경로를 적는다.

검토는 백그라운드로 돌고, 끝나면 Claude Code가 판정을 알린다.
- `PASS`: 고쳐야 할 지적이 없다.
- `FAIL`: 고쳐야 할 지적이 있다.
  고치라고 답하면 Claude Code가 문서를 고치고 재검토한다.
- `NEEDS_CLARIFICATION`: 판단에 필요한 입력이 부족하다.
  Claude Code가 프로젝트 문서에서 답을 찾고, 찾지 못한 것은 사용자에게 물은 뒤 다시 검토한다.
- `BLOCKED`: 검토를 끝내지 못했거나 판정을 믿을 수 없다.
  검토하는 동안 프로젝트 파일이 바뀌거나, agy가 10분 안에 끝나지 않거나, 프로젝트 파일을 확인하는 일이 한 번에 2분을 넘긴 경우도 여기에 든다.

재검토하거나 답을 넣어 다시 검토할 때는 권한 설정에 따라 실행 승인을 묻는 경우가 있다.

## 현재 상태
세 커맨드로 검토하고, 문서를 고친 뒤 재검토하거나 질문에 답해 다시 검토하는 것까지 구현했다.
Windows의 전체 흐름은 아직 확인하지 않았다.

## 문서
- [ROADMAP.md](./ROADMAP.md)
- [docs/product.md](./docs/product.md)
- [docs/design.md](./docs/design.md)

## 라이선스
[MIT](./LICENSE)
