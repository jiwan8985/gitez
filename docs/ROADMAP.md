# gez 보완 개발 로드맵

> 외부 서비스 소개 플랫폼 입점 제안을 계기로, 공개 노출 전에 필요한 보완 사항과 추가 기능을 정리한 문서입니다.
> 작성일: 2026-12-18 · 기준 커밋: `ce2bbf4`

현재 기능 범위(CLI 51개 명령, TUI, Web GUI)는 충분합니다. 공개 노출 전 부족한 부분은 기능 수가 아니라 **보안 · 설치 경험 · 신뢰도** 쪽입니다.

---

## 🔴 P0 — 공개 전 필수

### 1. Web GUI 보안

| 문제 | 위치 | 영향 |
|---|---|---|
| 모든 인터페이스에 바인딩 (`":7777"`) | `internal/webui/server.go` `ListenAndServe` | 같은 Wi‑Fi·사내망의 누구나 접속 가능 |
| 인증 없음 + `/api/run` `type: "shell"` 임의 명령 실행 | `internal/webui/server.go` `handleRun` | 원격 명령 실행 |
| Content-Type 검사 없이 JSON 디코딩 | `internal/webui/server.go` 각 POST 핸들러 | 악성 웹페이지가 `text/plain` POST로 `localhost:7777` 호출 → **CSRF로 로컬 명령 실행** |
| SSE 응답에 `Access-Control-Allow-Origin: *` | `internal/webui/server.go` `handleStream` | 타 출처에서 작업 출력 열람 가능 |
| `/api/browse` 파일시스템 전체 탐색 | `internal/webui/server.go` `handleBrowse` | 디렉터리 구조 노출 |

**조치**
- [ ] 기본 바인딩을 `127.0.0.1`로 변경, 외부 접속은 `--host` 플래그로만 허용
- [ ] 실행 시 랜덤 세션 토큰 생성 → 브라우저 URL로 전달, 모든 API에서 검증 (Jupyter 방식)
- [ ] `Origin` / `Host` 헤더 검증 (DNS rebinding 방지 포함)
- [ ] POST 요청에 `Content-Type: application/json` 강제
- [ ] `Access-Control-Allow-Origin: *` 제거
- [ ] `shell` 타입 제거 또는 등록된 커스텀 명령만 실행하도록 제한
- [ ] `/api/browse` 범위를 홈 디렉터리 이하 등으로 제한

### 2. 설치 / 배포

- [ ] **GoReleaser + GitHub Actions**로 태그 push 시 GitHub Releases에 바이너리 자동 배포 (현재 Go 설치 필수 → 진입장벽)
- [ ] `go.mod` 모듈 경로를 `gez` → `github.com/jiwan8985/gitez`로 변경 (`go install ...@latest` 지원)
- [ ] 바이너리 다운로드형 설치 스크립트 (`curl -fsSL ... | sh`)
- [ ] Homebrew tap, Scoop / winget 매니페스트

### 3. 저장소 기본 요건

- [ ] `LICENSE` 파일 추가 (README에 MIT 배지만 있고 파일 없음)
- [ ] README의 Go 버전(`1.22+`)과 `go.mod`(`1.24.2`) 일치시키기
- [ ] 리포명(gitez)과 바이너리명(gez) 관계를 README 첫머리에 명시하거나 통일

---

## 🟠 P1 — 신뢰도 · 완성도

| 항목 | 현재 | 할 일 |
|---|---|---|
| 테스트 | `_test.go` 0개 | `internal/git/runner.go`, webui 핸들러부터 임시 git 저장소 기반 테스트 |
| CI | 없음 | GitHub Actions: build · vet · test · OS 매트릭스 (linux/macos/windows) |
| 스크린샷 / 데모 | 없음 | README 상단에 Web GUI 스크린샷 + GIF |
| 변경 이력 | 없음 | `CHANGELOG.md` (자체 `gez changelog` 활용) |
| 영문 문서 | 한국어만 | `README.en.md` |
| 위험 작업 확인 | 일부 | discard · clean · reset-to · branch 삭제 · force push 전 확인 모달 + 영향 범위 미리보기 |
| 업데이트 | `--version`만 | 새 버전 알림, `gez update` 자가 업데이트 |
| 오류 처리 | `json.Decode` 오류 무시 | 입력 검증 및 일관된 오류 응답 |
| 기여 문서 | 없음 | `CONTRIBUTING.md`, 이슈/PR 템플릿, `SECURITY.md` |

---

## 🟢 P2 — 있으면 좋은 기능

### Web GUI
- [ ] 충돌(conflict) 해결 UI — ours/theirs 선택, 3-way 비교
- [ ] 대화형 리베이스 GUI — 드래그로 순서 변경, squash, drop
- [ ] 줄 단위(line) 스테이징 (현재 hunk 단위)
- [ ] 다크/라이트 테마, 단축키 도움말 (`?`)
- [ ] GitHub / GitLab 연동 — PR 목록·생성, CI 상태 배지
- [ ] 대형 저장소 대응 — 커밋 그래프 가상 스크롤

### 편의 기능
- [ ] AI 커밋 메시지 생성 (diff 기반 Conventional Commit 추천)
- [ ] 워크스페이스 일괄 작업 (전체 프로젝트 fetch / pull)
- [ ] 시스템 트레이 상주 / 데스크톱 앱 패키징 (Wails 등)
- [ ] 커밋 서명(GPG/SSH) 설정 마법사
- [ ] 다국어(i18n) — 메시지 영/한 분리

---

## 권장 진행 순서

1. **P0-1 보안 수정** — 보안 구멍이 있는 상태로 노출되면 오히려 평판에 악영향
2. LICENSE 추가 · 모듈 경로 수정 · GoReleaser 배포
3. README 스크린샷/GIF + 한 줄 설치 명령
4. CI + 기본 테스트
5. 플랫폼 등록 회신 → P2는 공개 로드맵으로 운영
