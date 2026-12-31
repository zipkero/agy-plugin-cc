# doc-review

## 요약
Claude Code에서 `spec.md`·`design.md`·`implement.md`를 agy로 독립 검토하는 커맨드 3개와 Go 래퍼를 만든다.

## 상태
- [x] SPEC
- [x] DESIGN
- [ ] IMPLEMENT

## 문서
- [spec.md](./spec.md)
- [design.md](./design.md)
- [implement.md](./implement.md)

## 작업 히스토리
- 2026-12-24: SPEC 작성
- 2026-12-24: SPEC 수정(지원 OS, 불러오는 방법, 참고 문서 정의, 검증 방법)
- 2026-12-24: DESIGN 작성
- 2026-12-24: SPEC 수정, DESIGN 수정(지원 OS에서 Linux 제외, 재검토 횟수 제한 삭제)
- 2026-12-24: IMPLEMENT 체크리스트 작성
- 2026-12-24: SPEC 수정, DESIGN 수정(Go 1.27 이상, 커맨드 절차는 사용자가 직접 확인)
- 2026-12-25: SPEC 수정(feature 폴더를 찾지 못한 경우), DESIGN 수정(실제 agy가 낸 지적 반영), task-001을 `[ ]`로 되돌림
- 2026-12-25: DESIGN 수정(링크 글자 안의 백틱 값, 판정과 함께 온 질문), task-003을 `[ ]`로 되돌림
- 2026-12-26: SPEC 수정, DESIGN 수정(필수 키가 빠진 agy 응답), task-004 시작
- 2026-12-26: SPEC 수정, DESIGN 수정(git이 프로젝트를 통째로 무시하는 경우), task-004를 `[ ]`로 되돌림
- 2026-12-26: DESIGN 수정(실제 agy가 낸 지적 4개 반영)
- 2026-12-31: SPEC 수정, DESIGN 수정(실행 전후의 파일 비교 삭제), task-004·task-005·task-007을 `[ ]`로 되돌림
