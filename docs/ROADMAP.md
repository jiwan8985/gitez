# gez 보완 개발 로드맵

> 외부 서비스 소개 플랫폼 입점 제안을 계기로, 공개 노출 전에 필요한 보완 사항과 앞으로 넣을 수 있는 기능을 정리한 문서입니다.
> 작성일: 2026-12-18 · 최종 갱신: 2026-12-18 · 기준 브랜치: `develop` · 최신 태그: `v0.7.0`

**범례**
- 우선순위: 🔴 P0 공개 전 필수 · 🟠 P1 신뢰도/완성도 · 🟢 P2 차별화 기능 · ⚪ P3 장기/실험
- 난이도: **S** 반나절 이하 · **M** 1~3일 · **L** 1주 이상

---

## 목차

1. [현재 상태 요약](#1-현재-상태-요약)
2. [마일스톤](#2-마일스톤)
3. [🔴 P0 — 공개 전 필수](#3--p0--공개-전-필수)
4. [🟠 P1 — 신뢰도 · 완성도](#4--p1--신뢰도--완성도)
7. [진행 기록](#7-진행-기록)
5. [전체 기능 후보 목록](#5-전체-기능-후보-목록)
6. [하지 않을 것](#6-하지-않을-것)

---

## 1. 현재 상태 요약

| 영역 | 현재 보유 | 빠진 것 |
|---|---|---|
| CLI | 51개 명령 (commit, branch, rebase, bisect, worktree, submodule, sparse, flow, changelog, doctor …) | 비대화형 모드(`--yes`, `--json`) 일관성 |
| TUI | stage · hunk stage · diff · log · 브랜치 전환, 마우스 클릭 | 충돌 해결, 검색, 테마 |
| Web GUI | Changes / History / Branches / Graph / Tags / Stash / Commands / Workspace 탭, 폴더 브라우저, rebase·squash·clean 모달, blame, file log, `?` 단축키 도움말, **보안(토큰 인증·CSRF 방어 등) ✅**, **줄 단위 stage · split/단어/이미지 diff · 커밋 보조(린트·서명·비밀정보 경고) ✅** | 충돌 해결, 테마 |
| 워크스페이스 | `ws add/rm/rename/ls/status/pull/fetch/sync/foreach/go` | GUI에서 일괄 작업, 그룹/태그 |
| 연동 | VSCode tasks.json, `gez pr` (PR URL 열기), 커스텀 명령 자동 감지 (Makefile·ps1·package.json) | GitHub/GitLab API, 에디터 확장 |
| 배포 | `make release` 크로스 컴파일, `install.sh`(소스 빌드) | Releases 자동화, 패키지 매니저 |
| 품질 | 테스트 15개 (`internal/webui`, `internal/git`) | CI 없음, LICENSE 파일 없음, 나머지 패키지 테스트 |

---

## 2. 마일스톤

| 버전 | 목표 | 포함 항목 |
|---|---|---|
| **v0.8.0** — 안전한 공개 | 플랫폼 등록 가능한 최소 조건 | P0 전체 (보안 · 배포 · 저장소 기본 요건) |
| **v0.9.0** — 신뢰도 | "써봐도 되겠다"는 인상 | P1 전체 (테스트 · CI · 스크린샷 · 영문 README · 위험 작업 보호) |
| **v1.0.0** — 정식 | GUI만으로 일상 작업 완결 | 충돌 해결 UI, 줄 단위 stage, 대화형 rebase GUI, 자가 업데이트, 테마 |
| **v1.1~1.x** — 차별화 | 다른 Git GUI와 구분되는 기능 | GitHub/GitLab 연동, AI 커밋 메시지, 워크스페이스 대시보드 고도화 |
| **v2.x** — 확장 | 플랫폼 확대 | VSCode 확장, 데스크톱 앱 패키징, 플러그인 시스템 |

---

## 3. 🔴 P0 — 공개 전 필수

### 3.1 Web GUI 보안 (v0.8.0, 난이도 M) — ✅ 완료

#### 현재 문제

| # | 문제 | 위치 | 공격 시나리오 |
|---|---|---|---|
| S1 | 모든 인터페이스 바인딩 `":7777"` | `internal/webui/server.go` `ListenAndServe` | 같은 Wi‑Fi·사내망 사용자가 `http://<내IP>:7777` 접속 → 모든 기능 사용 |
| S2 | 인증 없음 | 모든 `/api/*` | S1·S3과 결합 시 무제한 접근 |
| S3 | POST 핸들러가 Content-Type을 확인하지 않고 JSON 디코딩 | `handleRun` 외 전 POST 핸들러 | 사용자가 gez를 켜둔 채 악성 사이트 방문 → 사이트가 `fetch('http://localhost:7777/api/run', {method:'POST', body:'{"type":"shell","cmd":"..."}'})` (text/plain은 preflight 없음) → **로컬 명령 실행** |
| S4 | `/api/run` `type: "shell"` / `"git"` / `"builtin"` 임의 인자 실행 | `handleRun` | S2·S3 경유 원격 명령 실행 |
| S5 | SSE에 `Access-Control-Allow-Origin: *` | `handleStream` | 타 출처에서 작업 출력(경로·소스 일부) 열람 |
| S6 | `/api/browse` 경로 제한 없음 | `handleBrowse` | 파일시스템 디렉터리 구조 노출 |
| S7 | DNS rebinding 방어 없음 | 전체 | 공격자 도메인을 127.0.0.1로 재바인딩해 동일 출처로 위장 |

#### 구현 사양 — ✅ 완료 (develop)

- [x] **바인딩**: 기본 `127.0.0.1:<port>`. `--host 0.0.0.0` 지정 시에만 외부 허용 + 시작 시 경고 출력
- [x] **세션 토큰**
  - 시작 시 `crypto/rand` 32바이트 → hex 토큰 생성
  - 브라우저는 `http://127.0.0.1:7777/?token=<t>`로 열고, 첫 요청에서 `HttpOnly; SameSite=Strict` 쿠키로 교환 후 URL에서 토큰 제거(리다이렉트)
  - 모든 `/api/*`는 쿠키 또는 `X-Gez-Token` 헤더 검증, 실패 시 401
  - `--token <값>` / `GEZ_TOKEN` 환경변수로 고정 토큰 허용 (스크립트 연동용)
- [x] **Host 검증**: loopback 바인딩 시 `Host` 헤더가 `127.0.0.1` / `localhost` / `[::1]` + 포트가 아니면 403 (S7 차단). `--host`로 외부 바인딩 시에는 토큰으로만 인증
- [x] **Origin 검증**: 상태 변경 요청(POST/DELETE)은 `Origin`이 자기 자신이 아니면 403
- [x] **Content-Type 강제**: POST/DELETE는 `application/json`만 허용 → 단순 요청 CSRF 차단
- [x] **CORS 헤더 제거**: `Access-Control-Allow-Origin: *` 삭제
- [x] **`/api/run` 축소**
  - `shell` 타입 제거 (커스텀 명령은 `custom` 타입으로 이름만 받아 실행)
  - `git` 타입도 제거 (프론트엔드 미사용 — 개별 API가 필요한 git 작업을 담당)
  - `builtin`은 `gez-commands` 목록에 있는 명령만 허용
- [x] **`/api/browse` 제한**: `--browse-root` 옵션으로 폴더 탐색·`?dir=` 전환 범위 제한 (`..`·심볼릭 링크 이탈 차단)
  - 기본값은 제한 없음으로 결정 — 토큰 인증으로 본인만 접근 가능하고, 홈 밖 드라이브(예: `D:\Projects`)의 저장소를 쓰는 경우가 많음
- [x] **미들웨어 구조**: `Handler()`에서 `withSecurity(mux)` 한 겹으로 감싸 핸들러별 누락 방지
- [x] **보안 헤더**: `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'self'`, `X-Frame-Options: DENY`

#### 완료 기준
- [x] 다른 기기에서 `<IP>:7777` 접속 불가
- [x] 토큰 없이 `curl -X POST localhost:7777/api/commit` → 401
- [x] 외부 Origin에서 `text/plain` POST → 403/415
- [x] 보안 미들웨어 단위 테스트 통과 (`internal/webui/security_test.go`)

#### 후속 과제
- [x] git 인자로 쓰이는 요청 값(브랜치명·해시 등)이 `-`로 시작하지 않는지 검증 (옵션 주입 방지) — 20곳, `?n=`은 숫자만 허용

### 3.2 설치 / 배포 (v0.8.0, 난이도 M)

- [ ] **모듈 경로 변경**: `go.mod` `module gez` → `module github.com/jiwan8985/gitez`, 전체 import 수정
  - 완료 기준: `go install github.com/jiwan8985/gitez@latest` 성공 (바이너리명은 `gitez` → 필요 시 `cmd/gez/main.go`로 진입점 이동해 `.../gitez/cmd/gez@latest`로 `gez` 설치)
- [ ] **GoReleaser** (`.goreleaser.yaml`)
  - 대상: darwin amd64/arm64, linux amd64/arm64, windows amd64/arm64
  - 산출물: tar.gz / zip, `checksums.txt`, 버전은 `-X main.version={{.Version}}`
  - 릴리스 노트 자동 생성 (Conventional Commits 그룹)
- [ ] **GitHub Actions** `release.yml`: `v*` 태그 push → GoReleaser 실행
- [ ] **설치 스크립트 개편**: `install.sh`를 소스 빌드 → 최신 Release 바이너리 다운로드 + 체크섬 검증으로 변경, `install.ps1` 추가
- [ ] **패키지 매니저**: Homebrew tap(`jiwan8985/homebrew-tap`), Scoop bucket, winget 매니페스트 (GoReleaser로 자동화)
- [ ] **Linux 패키지**: `.deb` / `.rpm` (GoReleaser nfpm)

### 3.3 저장소 기본 요건 (v0.8.0, 난이도 S) — 🟡 일부 남음

- [x] `LICENSE` (MIT) 파일 추가
- [x] README 요구사항 `Go 1.22+` ↔ `go.mod` `1.24.2` 일치 → README · `docs/install.md` 모두 `1.24+`
- [x] README 첫머리에 "리포명 gitez / 명령어 gez" 명시
- [ ] README 설치 섹션을 "바이너리 설치"를 1순위로 재구성 — **3.2 Releases 배포 후 진행** (없는 바이너리를 안내하지 않기 위해 보류)
- [ ] GitHub 리포 About: 설명 · 토픽 · 홈페이지 링크 — **GitHub 웹에서 직접 입력** (로컬에 `gh` CLI 없음)
  - 설명: `브라우저 GUI + TUI + CLI로 git을 쉽게 — 여러 프로젝트를 한 곳에서 (Go, 단일 바이너리)`
  - 토픽: `git` `git-gui` `git-client` `tui` `cli` `golang` `developer-tools` `korean`
  - 홈페이지: 문서 사이트 생기기 전까지 비워 둠
- [x] `.gitignore`에 개인 파일 패턴 정리 (루트 캡처 이미지, `.env`, IDE 설정)

---

## 4. 🟠 P1 — 신뢰도 · 완성도

### 4.1 테스트 (v0.9.0, 난이도 L)

- [ ] 테스트 헬퍼: `t.TempDir()`에 `git init` + 커밋 생성하는 `testrepo` 패키지 (현재는 테스트 파일별 헬퍼)
- [ ] `internal/git/runner.go` — ~~status 파싱~~ ✅, 브랜치 목록, ahead/behind 계산
- [ ] `internal/webui` — `httptest`로 주요 API (~~status~~ ✅, stage, commit, branch, stash) + ~~보안 미들웨어~~ ✅
- [ ] `internal/custom/detect.go` — Makefile / package.json / ps1 감지
- [ ] `internal/workspace` — 등록·이름 변경·삭제, 설정 파일 마이그레이션
- [ ] `internal/flow` — feature/release/hotfix 시나리오
- [ ] 목표 커버리지: 핵심 패키지 60% 이상

### 4.2 CI (v0.9.0, 난이도 S)

- [ ] `ci.yml`: push/PR 시 `go build`, `go vet`, `go test -race`, OS 매트릭스(ubuntu/macos/windows)
- [ ] `golangci-lint`
- [ ] `govulncheck` (의존성 취약점)
- [ ] Dependabot (gomod, github-actions)
- [ ] README에 CI · Release · Go Report Card 배지

### 4.3 문서 · 첫인상 (v0.9.0, 난이도 M)

- [ ] README 상단에 Web GUI 스크린샷 3장 (Changes / Graph / Workspace) + 30초 데모 GIF
- [ ] TUI 데모 (asciinema 또는 [vhs](https://github.com/charmbracelet/vhs))
- [ ] `README.en.md` 영문판, 상단에 언어 전환 링크
- [ ] `CHANGELOG.md` — `gez changelog`로 생성, 릴리스마다 갱신
- [ ] "다른 도구와 비교" 섹션 (lazygit · GitKraken · SourceTree · GitHub Desktop 대비 장점)
- [ ] 문서 사이트 (GitHub Pages + 기존 `docs/*.md`)
- [ ] 서비스 소개용 한 줄 소개 · 3줄 소개 문구

### 4.4 안정성 · UX (v0.9.0, 난이도 M)

- [ ] **위험 작업 보호**: discard · clean · reset --hard · 브랜치 삭제 · force push · stash drop
  - 영향 범위 미리보기 (지워질 파일 목록, 사라질 커밋 수)
  - 실행 직전 자동 백업 ref (`refs/gez/backup/<timestamp>`) → `gez undo`로 복구
- [ ] force push는 항상 `--force-with-lease` 사용
- [ ] API 입력 검증: `json.Decode` 오류 무시 제거, 필수 필드 검사, 일관된 `{error, code}` 응답
- [ ] 장시간 작업 취소 버튼 (SSE 작업 kill)
- [ ] 서버 종료 시 실행 중 작업 정리 (graceful shutdown)
- [ ] 포트 사용 중이면 다음 빈 포트 자동 선택
- [ ] 저장소가 아닌 폴더에서 실행 시 안내 화면 (init / clone / 최근 저장소)
- [ ] 오류 메시지 한국어화 + 해결 방법 안내 (예: 인증 실패 → `gez doctor` 안내)

### 4.5 업데이트 (v0.9.0, 난이도 S)

- [ ] 하루 1회 GitHub Releases 최신 버전 확인 → 새 버전 알림 (`GEZ_NO_UPDATE_CHECK=1`로 끄기)
- [ ] `gez update` 자가 업데이트 (체크섬 검증)

### 4.6 커뮤니티 (v0.9.0, 난이도 S)

- [ ] `CONTRIBUTING.md` (빌드 · 테스트 · 커밋 규칙)
- [ ] `SECURITY.md` (취약점 제보 경로)
- [ ] 이슈 템플릿 (버그 / 기능 제안), PR 템플릿
- [ ] `CODE_OF_CONDUCT.md`
- [ ] GitHub Discussions 활성화

---

## 5. 전체 기능 후보 목록

### 5.1 Web GUI

#### 변경사항 / 커밋 — ✅ 완료 (2026-12-18)
| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| ✅ 줄 단위 stage/unstage | 🟢 P2 | M | diff에서 줄 클릭(Shift+클릭 범위) → 선택 줄만 stage/unstage |
| ✅ side-by-side diff | 🟢 P2 | M | unified / split 전환 |
| ✅ 단어 단위 diff 하이라이트 | 🟢 P2 | S | 바뀐 줄 쌍의 단어 단위 비교 (브라우저에서 계산) |
| ✅ 구문 강조 | 🟢 P2 | M | 언어별 syntax highlight |
| ✅ 이미지 diff | ⚪ P3 | M | 전/후 나란히, 오버레이(투명도 슬라이더) |
| ✅ 공백 무시 토글 | 🟢 P2 | S | `-w` 옵션 |
| ✅ 커밋 메시지 히스토리 | 🟢 P2 | S | 🕘 최근 메시지 30개 재사용 |
| ✅ 커밋 메시지 린트 | 🟢 P2 | S | 제목 길이·빈 줄·Conventional 형식 실시간 검사 (저장소가 Conventional을 쓰면 자동 적용) |
| ✅ 커밋 템플릿 / Co-author 추가 | 🟢 P2 | S | 📋 `commit.template` 삽입, 👥 `Co-authored-by` 트레일러 |
| ✅ amend 체크박스 | 🟢 P2 | S | 체크 시 마지막 커밋 메시지를 불러와 수정 |
| ✅ GPG/SSH 서명 커밋 표시 · 설정 | 🟢 P2 | M | History 상세 서명 배지, ⚙ 설정 모달, 커밋 폼 🔏 체크박스 |
| ✅ `.gitignore`에 추가 (우클릭) | 🟢 P2 | S | untracked 파일/확장자/폴더 단위 |
| ✅ 파일 열기 (에디터 연동) | 🟢 P2 | S | `gez.editor` → `$GEZ_EDITOR` → PATH의 `code`·`idea` 등 → 기본 앱 |
| ✅ 대용량 파일 / LFS 경고 | ⚪ P3 | S | 커밋 전 staged 크기 검사 (기본 5 MB, `gez.largeFileThreshold`) |
| ✅ 비밀정보 커밋 경고 | 🟢 P2 | M | `.env`·키 파일명, AWS·GitHub·Slack·API 키·개인 키 패턴 감지 |

#### 충돌 해결
| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| 충돌 파일 목록 · 상태 배너 | 🟢 P2 | S | merge/rebase/cherry-pick 진행 중 표시 |
| ours/theirs 한 번에 선택 | 🟢 P2 | S | 파일 단위 |
| 블록 단위 충돌 해결 에디터 | 🟢 P2 | L | 3-way (base / ours / theirs) + 결과 편집 |
| continue / abort / skip 버튼 | 🟢 P2 | S | rebase·merge·cherry-pick 공통 |
| 외부 mergetool 실행 | 🟢 P2 | S | `git mergetool` 연동 |

#### 히스토리 / 그래프
| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| 대화형 rebase GUI | 🟢 P2 | L | 드래그 순서 변경, pick/squash/fixup/drop/reword |
| 커밋 그래프 가상 스크롤 | 🟢 P2 | M | 수만 커밋 저장소 대응 |
| 그래프 필터 | 🟢 P2 | M | 브랜치 · 작성자 · 기간 · 경로 |
| 두 커밋/브랜치 비교 | 🟢 P2 | M | `A..B` diff 및 커밋 목록 |
| 커밋 드래그 → cherry-pick | ⚪ P3 | M | 그래프에서 브랜치로 드롭 |
| 브랜치 드래그 → merge/rebase | ⚪ P3 | M | |
| 파일 히스토리 타임라인 | 🟢 P2 | M | 파일의 시점별 내용 탐색 |
| blame 개선 | 🟢 P2 | M | 해당 커밋 이전 blame으로 이동 |
| reflog GUI | 🟢 P2 | M | 잃어버린 커밋 복구 |
| bisect GUI | ⚪ P3 | M | good/bad 버튼 진행 |
| 커밋 링크 공유 | ⚪ P3 | S | 원격 호스팅 커밋 URL 복사 |

#### 브랜치 / 원격
| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| 원격 브랜치 checkout (추적 생성) | 🟢 P2 | S | |
| 병합된 브랜치 일괄 정리 | 🟢 P2 | S | 로컬·원격 merged 브랜치 삭제 |
| ahead/behind 배지 | 🟢 P2 | S | 브랜치 목록 |
| 브랜치 보호 표시 | 🟢 P2 | S | main/develop 삭제·force push 차단 |
| remote 관리 GUI | 🟢 P2 | S | add / rename / set-url / prune |
| submodule / worktree GUI | ⚪ P3 | M | CLI 기능의 GUI 노출 |
| Git Flow GUI | 🟢 P2 | M | feature/release/hotfix start·finish 버튼 |

#### 화면 / 사용성
| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| 다크/라이트 테마 | 🟢 P2 | S | 시스템 설정 연동 |
| 명령 팔레트 (`Ctrl+K`) | 🟢 P2 | M | 모든 동작 검색 실행 |
| 단축키 사용자 정의 | ⚪ P3 | M | |
| 패널 크기 조절 · 레이아웃 저장 | 🟢 P2 | S | |
| 실시간 상태 갱신 | 🟢 P2 | M | 30초 폴링 → `fsnotify` + SSE 푸시 |
| 알림 토스트 · 작업 로그 패널 | 🟢 P2 | S | 실행한 git 명령 표시 (학습 효과) |
| "이 작업이 실행할 git 명령" 미리보기 | 🟢 P2 | S | 초보자 학습용 차별화 포인트 |
| 접근성 (키보드 내비게이션, ARIA) | ⚪ P3 | M | |
| 모바일 레이아웃 | ⚪ P3 | M | 읽기 전용 위주 |
| 다국어 (한/영) | 🟢 P2 | M | GUI 문자열 리소스 분리 |

### 5.2 TUI

| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| 충돌 해결 화면 | 🟢 P2 | M | ours/theirs 선택, continue/abort |
| 줄 단위 stage | 🟢 P2 | M | |
| 브랜치 · stash · 태그 패널 | 🟢 P2 | M | |
| 검색 (`/`) | 🟢 P2 | S | 파일 · 커밋 |
| 색상 테마 · 설정 파일 | ⚪ P3 | S | |
| 워크스페이스 전환 | 🟢 P2 | S | TUI 안에서 프로젝트 선택 |
| 커밋 그래프 | ⚪ P3 | M | |

### 5.3 CLI

| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| 전역 `--yes` / `--no-input` | 🟠 P1 | M | 대화형 프롬프트 없이 스크립트에서 사용 |
| `--json` 출력 | 🟢 P2 | M | status, log, ws 등 → 다른 도구 연동 |
| `gez explain <git명령>` | 🟢 P2 | S | git 명령 의미 한국어 설명 (학습 도구) |
| `gez undo` 범위 확대 | 🟢 P2 | M | 마지막 N개 작업 히스토리 기반 되돌리기 |
| `gez sync` 충돌 시 안내 | 🟢 P2 | S | |
| `gez stats` 시각화 | ⚪ P3 | S | 작성자/기간별 차트 (터미널) |
| `gez lfs` | ⚪ P3 | S | Git LFS 설정 도우미 |
| `gez secrets` | ⚪ P3 | M | 커밋 히스토리 비밀정보 스캔 |
| 셸 자동완성 강화 | 🟢 P2 | S | 브랜치 · 프로젝트명 동적 완성 |
| 설정 파일 통합 | 🟠 P1 | M | `~/.config/gez/config.toml` (포트, 테마, 에디터, 업데이트 확인) |

### 5.4 워크스페이스

| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| GUI 일괄 fetch/pull/sync | 🟢 P2 | S | CLI에 있는 `ws` 일괄 작업 GUI 노출 |
| 프로젝트 그룹 / 태그 | 🟢 P2 | M | "회사", "개인" 등 묶음 |
| 폴더 스캔 자동 등록 | 🟢 P2 | S | 하위 폴더 git 저장소 일괄 등록 |
| 대시보드 | 🟢 P2 | M | 미커밋 · 미푸시 · 뒤처진 프로젝트 하이라이트 |
| 즐겨찾기 / 최근 저장소 | 🟢 P2 | S | |
| 워크스페이스 내보내기/가져오기 | ⚪ P3 | S | 다른 PC로 설정 이전 |
| 여러 저장소 동시 브랜치 생성 | ⚪ P3 | M | 멀티 레포 기능 개발용 |

### 5.5 호스팅 서비스 연동 (GitHub / GitLab / Gitea / Bitbucket)

| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| 인증 | 🟢 P2 | M | `gh auth token` 재사용 또는 OS 키체인 저장 |
| PR/MR 생성 | 🟢 P2 | M | 제목·본문 자동 채움 (커밋 기반) |
| PR 목록 · 상태 · 리뷰 상태 | 🟢 P2 | M | |
| PR 브랜치 checkout | 🟢 P2 | S | |
| CI 상태 배지 | 🟢 P2 | M | 커밋/브랜치별 Actions 결과 |
| 이슈 연결 | ⚪ P3 | M | 브랜치명 ↔ 이슈 번호, 커밋 메시지 `#123` 링크 |
| 원격 저장소 생성 + 첫 push | ⚪ P3 | M | `gez init` 연장 |
| 릴리스 생성 | ⚪ P3 | M | 태그 + 체인지로그 → GitHub Release |

### 5.6 AI 기능 (선택, opt-in)

| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| 커밋 메시지 생성 | 🟢 P2 | M | staged diff → Conventional Commit 제안 |
| PR 설명 생성 | ⚪ P3 | M | 브랜치 커밋/diff 요약 |
| 커밋 분할 제안 | ⚪ P3 | L | 섞인 변경을 논리 단위로 나누기 |
| 충돌 해결 제안 | ⚪ P3 | L | |
| 자연어 → git 명령 | ⚪ P3 | M | "어제 커밋 되돌려줘" → 명령 미리보기 후 실행 |
| 코드 리뷰 요약 | ⚪ P3 | M | |

> AI 기능 원칙: 기본 꺼짐, API 키는 사용자 제공, 전송 전 diff 미리보기, 로컬 모델(Ollama 등) 선택 가능.

### 5.7 에디터 / 플랫폼 확장

| 기능 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| VSCode 확장 | ⚪ P3 | L | 사이드바에 gez Web GUI 웹뷰 |
| JetBrains 외부 도구 설정 생성 | ⚪ P3 | S | `gez vscode`와 같은 방식 |
| 데스크톱 앱 (Wails/Tauri) | ⚪ P3 | L | 브라우저 없이 독립 실행, 트레이 상주 |
| 시스템 트레이 / 메뉴바 | ⚪ P3 | M | 워크스페이스 상태 알림 |
| 플러그인 시스템 | ⚪ P3 | L | 사용자 스크립트로 메뉴·명령 추가 |
| 원격 서버 저장소 (SSH 터널) | ⚪ P3 | M | `gez gui --ssh host:/path` |

### 5.8 성능

| 항목 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| git 호출 결과 캐싱 | 🟢 P2 | M | status/branches 중복 호출 줄이기 |
| `/api/browse` 병렬화 | 🟢 P2 | S | 하위 폴더마다 `git rev-parse` 직렬 실행 → `.git` 존재 확인으로 대체 |
| 대형 diff 지연 로딩 | 🟢 P2 | M | 파일별 접기, 크기 제한 |
| `index.html`(130KB) 분리 · 압축 | ⚪ P3 | M | JS/CSS 분리, gzip, 캐시 헤더 |
| 동시 git 작업 잠금 | 🟠 P1 | S | `index.lock` 충돌 방지용 저장소별 뮤텍스 |

### 5.9 운영 / 관측

| 항목 | 우선 | 난이도 | 설명 |
|---|---|---|---|
| `--verbose` / 로그 파일 | 🟠 P1 | S | 문제 보고용 |
| `gez doctor` 확장 | 🟢 P2 | S | 버전 · OS · git 버전 · 설정 요약 출력 (이슈 첨부용) |
| 익명 사용 통계 | ⚪ P3 | M | 기본 꺼짐, 명시적 동의 시에만 |
| 크래시 리포트 안내 | ⚪ P3 | S | panic 시 이슈 템플릿 링크 출력 |

---

## 6. 하지 않을 것

범위를 지키기 위해 아래는 당분간 하지 않습니다.

- 자체 git 구현 (go-git 등으로 교체) — 시스템 git 호출 방식 유지
- 클라우드 계정 · 서버 동기화 — 로컬 우선 도구로 유지
- 다중 사용자 원격 접속 서버 모드 — 보안 부담이 큼 (필요 시 SSH 터널 권장)
- 코드 호스팅 기능 자체 (이슈 트래커, 위키 등)

---

## 7. 진행 기록

### 2026-12-18 — 3.1 Web GUI 보안 완료 (develop)

| 커밋 | 내용 |
|---|---|
| `e26af29` | 기본 바인딩 `127.0.0.1`, `--host` 옵션 + 외부 바인딩 경고 |
| `923a0c8` | 세션 토큰 인증 (쿠키 교환 · `X-Gez-Token` · `--token`/`GEZ_TOKEN`), Host·Origin·Content-Type 검증, 보안 헤더, CORS `*` 제거 |
| `47a19da` | `/api/run` `shell`·`git` 타입 제거, `builtin` 허용 목록 |
| `2b96144` | `--browse-root` 탐색 범위 제한 (`..`·심볼릭 링크 이탈 차단) |
| `ea85af4` | 보안 테스트 (`internal/webui/security_test.go`) |
| `70d4738` | `docs/webui.md` 보안 섹션, README 안내 |
| `3ae984a` | git 옵션 주입 차단 (ref 값 `-` 시작 거부, `?n=` 숫자 검증) |

검증: 실제 서버 + curl로 LAN 접속 차단, 토큰 없는 요청 401, 타 출처·text/plain POST 403/415, 위조 Host 403 확인. 테스트는 Windows · Linux 모두 통과.

### 2026-12-18 — 버그 수정: 파일 상태 오표시 (develop)

| 커밋 | 내용 |
|---|---|
| `e7ca2a0` | git 출력 전체를 `TrimSpace`하면서 status 첫 줄의 앞 공백이 사라져, 첫 번째 미스테이징 파일이 staged로 표시되고 경로 첫 글자가 잘리던 문제 (`cmd/gui.go` → `md/gui.go`) |

- Web GUI: `status --porcelain=v1 -z` 파싱으로 교체 — 공백·한글 파일명, rename 원본 경로 정확히 처리
- CLI(`gez status`, `commit`, `diff`, `restore`, `reset` 등): `git.RunRaw`로 앞 공백 보존, `core.quotePath=false`로 한글 파일명 표시
- 회귀 테스트: `internal/webui/status_test.go`, `internal/git/runner_test.go`

### 2026-12-18 — 3.3 저장소 기본 요건 (develop)

| 커밋 | 내용 |
|---|---|
| `400f3a3` | MIT `LICENSE` 추가 |
| `7b57a40` | Go 요구 버전 `1.24+`로 통일, 저장소명·명령어명 안내, README 라이선스 링크 |
| `ae0a7f5` | `.gitignore` 패턴 추가 |

보류: 바이너리 설치 우선 README(3.2 이후), GitHub About(웹에서 직접 입력)

> CI/CD · GitHub Actions 항목(3.2 GoReleaser·release.yml, 4.2 CI)은 GitHub Pro 전환 후 진행 예정.

### 2026-12-18 — 5.1 Web GUI 변경사항 / 커밋 (develop)

| 커밋 | 내용 |
|---|---|
| `3e937ff` | diff 공백 무시 토글, 단어 단위 하이라이트 |
| `cbe2b60` | side-by-side(split) diff |
| `82352b1` | 줄 단위 stage/unstage |
| `96565c5` | fix: `Ctrl+Enter` 커밋 단축키가 동작하지 않던 문제 |
| `ef2c9d4` | fix: 우클릭 메뉴에 파일·브랜치 이름이 HTML로 해석되던 문제(XSS) |
| `4f0cd2d` | 커밋 메시지 히스토리 · 템플릿 · Co-author · 실시간 린트 · amend 메시지 불러오기 |
| `e9947e9` | 커밋 서명(GPG/SSH) 상태 배지 · 설정 |
| `522f898` | 커밋 전 큰 파일 · 비밀정보 경고 |
| `ee12255` | 파일 우클릭: 에디터로 열기 · `.gitignore`에 추가 |
| `2f3aa73` | 이미지 diff (나란히 / 오버레이) |

- 줄 단위 stage: 브라우저에서 선택 줄만 담은 patch를 만들어 `git apply --cached --recount`. 파일 끝 개행 없음(`\ No newline`) 경계 처리 포함, 실제 git으로 무작위 150회 검증
- 커밋 폼: 🕘 최근 메시지, 📋 템플릿, 👥 Co-author, 실시간 린트, Amend 시 마지막 메시지 불러오기, 🔏 서명 체크박스 + ⚙ 서명 설정(SSH/GPG, 저장소/전역)
- 커밋 전 검사(`/api/commit/check`): 큰 파일(LFS 안내), 비밀정보 패턴 → 확인 대화상자. 줄에 `gez:allow-secret` 주석으로 예외
- 파일 우클릭: 에디터/기본 앱/폴더 열기, `.gitignore`에 추가 (파일·확장자·폴더)
- 이미지 diff: `/api/blob` (이미지 확장자만, `sandbox` CSP로 SVG 스크립트 차단)
- 테스트: `internal/webui/commitassist_test.go`

### 남은 기술 부채
- [ ] `internal/webui/server.go` gofmt 미적용 (이번 작업 이전부터, 별도 커밋으로 정리 필요)
- [ ] 브라우저에서 GUI 전체 흐름 수동 확인 (토큰 쿠키 교환 후 모든 탭 동작)

---

## 진행 원칙

1. **보안 먼저** — P0-3.1 완료 전에는 외부 플랫폼 등록·홍보하지 않음
2. 기능 추가 시 테스트 동반 (v0.9.0 이후)
3. GUI 기능은 "실행될 git 명령"을 보여준다 — 초보자 학습 도구라는 정체성 유지
4. 위험 작업은 항상 미리보기 + 백업 + undo 가능하게
