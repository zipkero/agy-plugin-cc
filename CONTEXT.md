# Context

저장: 2026-12-30 21:42 +09:00

## 현재 목표
Claude Code에서 agy(Antigravity CLI)로 feature 문서와 대화에서 정한 내용을 독립 검토하는 플러그인 `agy-plugin-cc`를 만든다.
지금은 네 커맨드(`/agy:spec-review`·`/agy:design-review`·`/agy:implement-review`·`/agy:review`)를 말로 요청해도 실행되게 바꾼 것을 실제로 써 보고 확인하는 단계다.
- 이유: 대화를 보지 않은 다른 모델의 검토를 받고 싶고, 커맨드를 직접 입력하지 않고도 부르고 싶다(사용자 진술).
- 마지막 요청: "웅 말로 요청가능하게 보통 agy:review 진행해줘 이런식으로 하니"(그렇게 말하면 된다고 답했고, 아직 실제로 불러 보지 않았다)

## 현재 상태
말로 요청할 수 있게 한 변경(`3021da6`)을 `main`에 푸시했고, 사용자가 설치한 플러그인도 `3021da6646cb`로 업데이트했다.
새 세션의 skill 목록에 `agy:*` 네 개가 나온다. 말로 불러서 실제로 검토가 도는 것은 아직 보지 못했다.
그 뒤의 세션에서는 남은 일을 정리하고 구현 위임 커맨드를 논의했으며, 코드와 feature 문서는 바꾸지 않았다.
- 마지막 검증: `3021da6`의 GitHub Actions에서 macOS와 Windows 테스트가 모두 통과했다(실행 52434839515). `/agy:review`는 마무리 검증 `approved`다.
- 멈춤 원인: 사용자가 상태 저장을 요청했다. 사용자가 `agy:review`를 말로 요청하거나 `대기 중인 사용자 응답`에 답하면 이어진다.
- Git: `main`, 저장 시점 HEAD `3021da6`, `origin/main`과 같음. 커밋 안 된 파일은 `CONTEXT.md`뿐이고, 사용자 요청으로 저장 직후 이 파일만 커밋해 푸시한다.
- 돌고 있는 백그라운드 작업: 없음

## 현재 작업 문서
- [conversation-review spec.md](features/20261228-002-conversation-review/spec.md)(design.md와 implement.md 없음)
- [doc-review implement.md](features/20261224-001-doc-review/implement.md)의 task-008

## 확정된 결정
- 사용자나 사용자가 실행한 커맨드가 요청할 때만 Claude가 커맨드를 부른다. 막는 장치는 커맨드 `description` 문구다 — 사용자, `docs/product.md` §정책, `features/20261224-001-doc-review/design.md` §3.1. `disable-model-invocation: true`로 직접 입력할 때만 실행하던 것을 뒤집었다.
- `/agy:review`는 문제만 지적하고 대안은 제안하지 않으며, Claude의 의견과 이유를 넘기지 않고, `FAIL` 뒤에도 파일을 고치지 않는다 — 사용자, `features/20261228-002-conversation-review/spec.md` §3·§5
- `아직 정하지 않음`에는 사용자가 아직 정하지 않았다고 말한 것만 넣는다 — 사용자, 같은 spec.md §5.3. "사용자가 정하지 않고 남겨 둔 것"이던 문구를 뒤집었다. Claude가 떠올린 질문이 들어가 agy가 그 문제를 지적하지 못하게 됐다.
- ROADMAP에서 M2를 뺐다 — 사용자, `ROADMAP.md`. 바꾸려던 자동 검토가 전역 설정에서 없어졌다.
- git이 알려 준 파일이 하나도 없을 때만 모든 파일을 비교하고 `git check-ignore`는 쓰지 않는다 — 사용자, `features/20261224-001-doc-review/design.md` §2.3
- agy의 제한 시간은 10분으로 유지한다 — 사용자, `features/20261224-001-doc-review/spec.md` §5.5
- `main`에 푸시한 것이 곧 배포본이다. `release` 브랜치는 만들지 않았다 — 사용자가 `release` 푸시를 멈췄고("release 는 스탑"), 배포 방식은 main이 설명했다. 문서에는 없다.
- 저장소는 공개이고 라이선스는 MIT다. 커밋에 Gmail 주소가 들어가도 된다 — 사용자. 이력은 2026-12-26에 새로 시작해 그 전 커밋은 남아 있지 않다.

## 작업 제약
- 커밋과 푸시는 사용자가 요청할 때만 한다.
- 검증은 가볍게 한다. Task 검증은 이번 변경과 관련 테스트만 보고, 구현을 일부러 틀리게 바꿔 보지 않는다. 사용자가 과한 검증을 지적했다("그렇게 심하게 하지는 않게 전역설정을 수정했었기 떄문에").
- 드문 경우를 막으려고 문서에 없는 규칙을 더하지 않고 한계로 알린다. `check-ignore` 규칙을 넓혔을 때 "이제 전혀 상관없는 기능아닌가?"라는 지적을 받았다.
- 문서에 사용자의 말을 그대로 옮겨 적지 않는다. `implement.md`의 인용을 지적받아 지웠다.
- 지침의 기준은 "어떻게 할지를 시키지 말고, 무엇이 되면 끝인지만 정해 준 뒤 다른 눈으로 확인하라"이다.
- 두 feature를 구현하고 검증하는 동안에는 실제 agy를 묻지 않고 부른다. 커맨드 절차는 `claude -p`로 확인하지 않고 사용자가 직접 본다(`CLAUDE.md` §검증 환경).
- 지금은 Windows 컴퓨터가 없다(사용자 진술).

## 알아낸 사실
- Claude가 커맨드를 불러도 `allowed-tools`가 적용돼 승인을 묻지 않고, 사용자가 다음 메시지를 보내면 풀린다. auto mode에서는 자동 검사가 막을 수 있다. 플러그인의 `commands/*.md`에도 같은지는 문서에 없다 — `code.claude.com/docs/en/skills`
- `/agy:review`를 직접 입력하면 첫 실행부터 백그라운드로 돌고 판정이 전달된다 — 2026-12-28에 지금 프롬프트를 검토해 `FAIL`과 지적 1개를 받았고, `ff43571`에서 고쳤다.
- 확인용 세션에서 실행 전에 보인 글과 agy에 넘긴 글이 다섯 번 모두 같았고, Claude의 의견은 넘어가지 않았다 — `features/20261228-002-conversation-review/spec.md` 마무리 검증 줄
- "고쳐야 할 지적"의 뜻을 지침에 더 자세히 적어도 결과가 달라지지 않았다. 결함 5개를 넣은 문서는 전후 3번씩 모두 찾았고, 실제 `design.md`는 전후 2번씩 모두 `PASS`였다 — 비교 파일은 지워 근거가 남아 있지 않다.
- GitHub의 macOS 머신이 부족하면 테스트가 15분쯤 기다리다 취소된다. 코드 문제가 아니다 — 실행 52289698099, 52293864659
- 설치한 플러그인은 `claude plugin marketplace update agy-plugin-cc`, `claude plugin update agy@agy-plugin-cc`, `/reload-plugins` 순서로 바꾼다. 버전은 커밋 번호로 나온다.

## 미확정 판단
- 말로 다시 요청했을 때 재검토인지 새 검토인지
  - 배경: 커맨드 본문은 "사용자가 커맨드를 새로 부르면 앞에서 쌓은 입력을 버린다"고 한다(`commands/review.md:66`, 다른 세 파일의 59행). `FAIL` 뒤에 "고치고 agy:review 다시 진행해줘"라고 말하면 Claude가 커맨드를 새로 불러, 직전 지적과 그대로 두기로 한 지적이 빠질 수 있다(가설).
  - 선택지: 재검토 요청이면 앞 지적을 이어받도록 커맨드 네 개의 문장을 고침(main의 추천) / 그대로 두고 써 보며 확인. 고치면 같은 뜻인 `features/20261228-002-conversation-review/spec.md` §5.9도 함께 고친다.
  - 확인할 곳: `대기 중인 사용자 응답`

## 시도했지만 실패한 접근
- 공개 저장소에 옛 이력을 강제 푸시로 덮기 — 옛 커밋이 번호로 열리고 활동 기록에 번호가 남아, 저장소를 지우고 새로 만들었다.
- `git check-ignore`로 통째로 무시된 프로젝트 찾기 — `.gitignore`에 `*`가 있는 자체 저장소를 잘못 막았다(`features/20261224-001-doc-review/design.md` §2.3).

## 대기 중인 사용자 응답
- "1번 문서 수정과 2번 재검토 문구 수정을 지금 진행할까요?" 1번은 `문서 반영 필요`의 두 항목이고, 2번은 `미확정 판단`의 재검토 문구다.
- "`/private/tmp/claude-501/s/960122865343/scratchpad` 폴더의 내용을 모두 지울까요? 지우면 되돌릴 수 없습니다." 2026-12-30에 보니 빈 폴더들과 옛 `implement.md` 사본 하나만 남아 있어 급하지 않다.

## 다음 작업
- 작업: 사용자가 `agy:review 진행해줘`처럼 말로 요청하면 `agy:review`를 불러 실제로 도는지 확인한다.
- 완료 기준: 넘길 내용이 화면에 먼저 나오고, 승인 창 없이 백그라운드로 실행되고, 판정과 결과 전체가 전달된다. 결과에 맞춰 `문서 반영 필요`의 검증 기록을 고친다.

## 먼저 읽을 파일
- [commands/review.md](commands/review.md)
- [conversation-review spec.md](features/20261228-002-conversation-review/spec.md)
- [CLAUDE.md](CLAUDE.md)
- [.claude/rules/commands.md](.claude/rules/commands.md)(커맨드를 고칠 때)

## 문서 반영 필요
- GitHub Actions의 macOS와 Windows 통과(실행 52434839515) — `features/20261228-002-conversation-review/spec.md` 마무리 검증 줄의 `미확인`에서 뺀다.
- Windows 확인에 `/agy:review`도 넣는다. 첫 검토부터 PowerShell here-string으로 한글을 넘기는데 task-008은 문서 커맨드 셋만 적고 있다 — `features/20261224-001-doc-review/implement.md` task-008 `결과`

## 다른 주제
- agy에 구현만 맡기는 커맨드(`/agy:implement`, 이름은 임시)
  - 결론: 사용자가 제안했고, main이 방식을 제시한 뒤 사용자가 "나중에"라고 해 보류했다. 확정한 것은 없고 문서에도 없다.
  - main의 제안: agy가 Task 하나나 feature 전체를 구현하고, 래퍼가 바뀐 파일을 알리고, Claude가 빌드·테스트를 돌린 뒤 `verifier`가 판정한다. 커밋과 feature 문서 수정은 맡기지 않는다.
  - 정할 것: agy에 셸 실행을 허용할지(추천: 파일 읽기·쓰기만), feature 문서 없는 요청도 받을지(추천: feature 문서만), 제한 시간과 시간을 넘겼을 때 남은 변경의 처리(추천: 30분, 되돌리지 않고 알림)
  - 부딪히는 결정: `ROADMAP.md` §보류·제외 범위가 구현 위임(`rescue`)을 제외했고, `docs/design.md` §불변 조건이 agy를 쓰기·셸 도구 없이 실행한다고 정했다. 만들려면 앞의 것은 뒤집고 뒤의 것은 검토 커맨드로 좁혀야 한다.
  - 열린 일: 사용자가 다시 꺼내면, 먼저 임시 가짜 프로젝트에서 격리한 agy가 파일을 고칠 수 있는지 실험한다. 확인된 적이 없고, `CLAUDE.md` §검증 환경의 허용 범위 밖이라 실제 agy 호출을 허락받아야 한다. 되면 위 세 가지를 정하고 `/spec-init`으로 간다.
- Windows 확인과 doc-review 마무리
  - 결론: Windows 컴퓨터가 생길 때까지 task-008을 `[ ]`로 둔다 — `features/20261224-001-doc-review/implement.md`
  - 열린 일: 사용자가 요청하면 따라 할 안내와 테스트용 프로젝트를 만든다. task-008이 끝나면 doc-review의 마무리 검증을 한다.
- 전역 `verification` skill
  - 결론: 이번에는 이 프로젝트에만 집중하기로 했다("일단은 여기에만 집중").
  - 열린 일: 없음. 지금 skill에는 구현을 일부러 틀리게 바꿔 돌리지 않는다는 기준이 이미 있다.
