# FuwaStudy（ふわスタ・仮）

小1から小3（将来は小6）まで長く育てられる、家庭向け学習アプリ。
「ヒント通りに押して終わる作業ゲー」を排除し、**文章理解と「なんで？」を考える力**を、**子ども版PDCA × 魔法石ガチャ・着せ替え・お部屋デコ × 3層顕微鏡アナリティクス**で支えます。

## アーキテクチャ

1リポジトリの**モジュラーモノリス**構成（フロント・バックエンド・DB移行・教材データを責務分離）。

```text
fuwastudy/
├── api/                  # OpenAPI スキーマ正本（Go / TS 型生成元）
├── apps/
│   ├── web/              # React (Vite + TypeScript) SPA / PWA
│   └── api/              # Go モジュラーモノリス（API + ビルド済みSPA配信）
│       ├── cmd/server/
│       └── internal/
│           ├── curriculum/  # 厳選スキルツリー・教科プラグイン・問題生成
│           ├── pdca/        # 練習・👑理解度テスト・触って納得復習・リベンジ判定
│           ├── analytics/   # 3層×最小スキル・反応時間・混同ペア・手書き履歴
│           ├── reward/      # ログインボーナス・魔法石・ガチャ・着せ替え・お部屋・手紙
│           ├── family/      # 家族認証・親PIN・2層LINE日次レポート
│           ├── character/   # 標準キャラ＆カスタムスキン仕様
│           └── platform/    # PostgreSQL(pgx) / R2 Storage / LINE / Auth
├── db/                   # PostgreSQL スキーマ＆Atlasマイグレーション
├── content/              # 教材マスター・音声＆イラスト素材生成パイプライン
├── docs/                 # 設計仕様書（design-spec.md）
└── .github/workflows/    # GitHub Actions CI（将来WIFでCloud RunへCD）
```

## 技術選定

- **フロントエンド**: React (Vite + TypeScript) SPA / PWA（体感速度0msのための1セット先読み＋非同期ログ送信）
- **バックエンド**: Go モジュラーモノリス（`internal/` 境界強制、`pgx` / `sqlc`）
- **DB & 移行**: PostgreSQL（初期は Neon 無料枠、スケール時は Cloud SQL へ接続URL切替のみ）＋ Atlas
- **ストレージ**: Cloudflare R2（S3互換・無料枠10GB＆転送無料、`Storage` interface で抽象化）
- **実行基盤**: GCP Cloud Run（初期は1コンテナでAPI＋ビルド済みSPA配信）＋ Cloud Scheduler ＋ Secret Manager
- **CI / レビュー**: GitHub Actions ＋ CodeRabbit

## ドキュメント

- 全体設計・仕様の正本: [docs/design-spec.md](./docs/design-spec.md)
- 開発規約・禁止事項: [AGENTS.md](./AGENTS.md)
