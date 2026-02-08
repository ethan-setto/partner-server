# Partner Server - Architecture & R&R

## 개요

Setto가 직접 운영하는 파트너 서비스 서버.
자체 서버를 구축할 수 없는 파트너(기부 단체, 후원 플랫폼 등)를 대리 운영한다.

외부 솔루션 파트너(카페24 등)는 자체 서버를 운영하며, wallet-server-sdk를 사용하여 Setto와 연동한다.
partner-server는 이들의 참조 구현(reference implementation) 역할도 한다.

## 엔티티 관계

```
Partner (계약 주체, API Key, 수수료 정책)
  └→ Merchant + Store (1:1) × N개
       └→ Product × N개
```

| 엔티티 | 역할 | 관리 주체 |
|--------|------|----------|
| Partner | Setto 계약 주체, API Key 보유, 수수료 정책 | setto-server |
| Merchant | 결제 정보 (지갑 주소, 수수료, 정산) | setto-server |
| Store | 상점 정보 (브랜딩, 상품 목록) | partner-server |
| Product | 상품 정보 | partner-server |

- Merchant와 Store는 1:1 관계
- Merchant = 결제 수신 단위, Store = 상점 진열 단위

## 파트너 유형

### 내부 파트너 (Setto 대리 운영 → partner-server)

| 파트너 | 서비스 | 수수료 | Merchant 등록 방식 |
|--------|--------|--------|-------------------|
| setto-donation | 기부/후원 (유니세프 등) | 0.3% | 관리자 수동 등록 (비영리 기관 확인 후) |
| setto-tipping | 인플루언서 후원 | 협의 | 크리에이터 폰인증 후 셀프 등록 |
| setto-commerce | 커머스 (크리에이터 상점) | 협의 | 크리에이터 폰인증 후 셀프 등록 |

- 각 서비스 그룹별 가상 Partner를 setto-server에 생성
- partner-server가 해당 Partner들의 API Key를 config로 보유

### 외부 파트너 (자체 서버 운영)

| 파트너 | 서비스 | 수수료 | Merchant 등록 방식 |
|--------|--------|--------|-------------------|
| 솔루션 파트너 | 카페24 같은 플랫폼 | 계약 협상 | 파트너 API로 직접 등록, 셀러 검증은 파트너 책임 |

## R&R (역할과 책임)

### setto-server (코어)
- Partner 등록 및 KYC (폰인증 필수)
- API Key 발급/관리
- Merchant 생성/관리 (결제 정보)
- 결제 처리, 정산
- 수수료 정책 관리

### partner-server (파트너 서비스)
- 내부 파트너 N개의 API Key를 config로 보유
- Store 관리 (상점 정보, 브랜딩)
- Product 관리 (상품 CRUD)
- Merchant 등록 경로 제공:
  - 셀프 가입: 크리에이터 폰인증 → Merchant+Store 생성 (tipping, commerce)
  - 관리자 등록: Setto 관리자가 직접 Merchant+Store 생성 (donation)
- 상점 페이지 서빙 (상품 목록, 결제 연동)

### wallet-server-sdk
- 파트너 서버 → setto-server 통신용 Go SDK
- 외부 파트너도 동일 SDK 사용

## 신원 검증 정책

| 대상 | 검증 방법 | 검증 주체 |
|------|----------|----------|
| Partner (계약자) | Setto 가입 + 폰인증 | Setto |
| Merchant (내부 - 기부) | 비영리 기관 확인 | Setto 관리자 |
| Merchant (내부 - 후원/커머스) | Setto 가입 + 폰인증 | Setto (partner-server) |
| Merchant (외부 파트너 하위) | 파트너 자체 검증 | 파트너 책임 (계약 명시) |

## 수수료 구조

```
결정 우선순위:
  1. Merchant 개별 수수료 (설정된 경우)
  2. Partner 기본 수수료 (fallback)
```

- Partner 단위로 기본 수수료 설정
- 필요 시 Merchant 단위로 개별 오버라이드 가능
