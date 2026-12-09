---
name: setup-go-guardrails
description: >-
  [DRAFT][Setup/Stack:Go] Go 프로젝트의 포맷·린트·의존 경계·지정 테스트와 최종 검증
  명령 및 훅을 구성할 때 사용한다. 변경/체크포인트/독립 검증의 범위를 구분하며
  전체 검사 자동 반복을 막는다. Go 코드가 없는 단순 문서 작업에는 사용하지 않는다.
metadata:
  status: draft
  version: "2.0"
  stages: [stage-1, stage-2, stage-3-a, stage-3-b]
  scopes: [stack:go]
  roles: [architect, implementer, reviewer-a, reviewer-b]
---

# Go 기계 검사와 범위 선택

도구는 문법·타입·의존 경계·자원 오류를 기계적으로 확인한다. 테스트 수나 전체 검사 횟수를 늘리는 것이 목표가 아니다. 실행 주기는 [범위 기반 리뷰](../eval-checkpoint-review/SKILL.md), 테스트 선택은 [요구사항 기반 테스트](../test-spec-driven/SKILL.md)를 따른다. 파일 구성은 [설정 참조](./references/go-guardrails-blueprint.md)를 사용한다.

## 구성할 경계

- 프로젝트의 실제 계층에 맞는 golangci-lint v2 설정과 gofmt. 정확성/오류 처리, HTTP·SQL 자원, 필요한 보안·복잡도 규칙을 선택한다. `depguard`로 의존 역전, `forbidigo`로 전용 spawn 경계 밖 직접 exec 같은 실제 우회를 차단한다.
- 변경 파일의 직접 패키지 lint/compile과 기능별 `go test -run`을 분리한다. 문서가 패키지 소속이 없다는 이유로 `./...`로 확대하지 않는다. embed 입력/fixture 변경은 실제 소비자만 선택한다.
- 공유 타입/의존성/스키마 변경은 직접 영향을 설명해 검사 범위를 넓힌다. 경계·빈 selector·잘못된 scope 선택 자체도 작은 fixture로 확인한다. “전체를 검사했으니 안전”으로 범위 도구 버그를 덮지 않는다.
- `full`은 전체 개발 완료 또는 완료 후 명시 독립 검증 명령이다. 중간 Slice나 push마다 자동 호출하지 않는다. `audit` 역시 명시한 감사 목적이 있을 때 선택한다.

## 훅과 속도

pre-commit은 포맷·직접 변경 패키지 lint/compile을 수행하고 이미 실행한 checkpoint 시나리오를 반복하지 않는다. 스킬 등의 필수 validator는 별도 유지한다. pre-push는 보호 ref 정책을 확인하며 기본으로 전체 테스트를 돌리지 않는다. 개발 완료 후 별도 검증자가 필요성을 명시하면 독립 full을 실행할 수 있다. 기본 경로의 push 허용은 release 검증 완료 증명이 아니며 서버 보호 브랜치/PR 인수 기준을 대체하지 않는다.

1~2초는 작은 증분 검사의 목표일 수 있지만 모든 프로젝트의 보장값이 아니다. 명령·selector·패키지 실행 시간을 확인하고 느린 E2E/빌드가 작은 편집마다 호출되는지 먼저 본다. 캐시 우회나 무조건 병렬화로 비용을 늘리지 않는다.

## 필요한 동적 검증

- 핵심 상태 전이·예산·권한 판정은 빠른 단위/회귀 테스트로 확인한다.
- 실제 경합/소유권/종료 계약이 바뀔 때 관련 다중 실행 시나리오와 `-race`를 사용한다. 모든 수정에 전체 race를 요구하지 않는다.
- parser/인코딩의 중요 입력 계약이나 재현 결함이 있으면 fuzz/속성 검증을 선택한다. parser마다 의무적으로 새 fuzz를 만들지 않는다.
- CLI/HTTP/프로세스 경계가 바뀌면 관련 사용자 여정의 실제 바이너리 smoke/E2E로 확인한다. 함수별·API별로 같은 daemon 여정을 복제하지 않는다.

## 코드에서 주의할 실제 계약

UTF-8 바이트 절단, DB check-then-act의 비원자성, 재시도 후 stale 카운터, 큰 입력의 argv 노출/길이, 자식 프로세스 stop/collect, 이미 dirty한 파일의 재변조·untracked 누락은 린트만으로 보장되지 않는다. 이번 요구와 관련된 경계만 테스트/리뷰에 포함한다.

셋업 완료 시 명령 선택·보호 ref 거부·빈 선택 거부·실제 검사 실패 전파를 확인한다. 전체 제품 검증이 아닌 훅/도구 변경 검증은 작은 임시 fixture로 끝낸다.
