# FuwaStudy GCP 本番デプロイ＆¥100予算自動停止ガイド

この手順書は、GCP コンソールを手動操作しながら **FuwaStudy を無料枠ベースで安全に本番公開**し、さらに **月額 ¥100 の予算上限に近づいたら自動で Cloud Run の外部公開を停止する安全装置（キルスイッチ）** を組むための実践ガイドです。

---

## 1. 全体構成と無料枠維持の 4 ルール

```text
[iPad / スマホ Safari (PWA)]
          │ HTTPS (同一オリジン: SPA + API + HttpOnly Cookie)
          ▼
[GCP Cloud Run (asia-northeast1)] ◄── GitHub Actions CD (.github/workflows/deploy.yml)
  │  min=0 / max=1 / 1vCPU / 256Mi       ▲ Workload Identity Federation (JSON鍵なし)
  ├──► Neon PostgreSQL (無料枠・Atlas で自動マイグレーション)
  ├──► Cloudflare R2 (無料枠・非公開バケット・短命署名付きURL)
  └──► LINE Messaging API (家族グループ日次レポート)
          ▲
[GCP Cloud Scheduler (1ジョブ・OIDC認証)]

[予算アラート ¥100] ──► [Pub/Sub] ──► [自動停止 Function] ──► Cloud Run の allUsers を削除
```

### 無料枠を維持する 4 ルール

| # | 対象 | 固定する設定・運用ルール | 理由（超過防止） |
|---|---|---|---|
| 1 | **Cloud Run** | `min-instances=0`, `max-instances=1`, `cpu=1`, `memory=256Mi`, `concurrency=40`, `timeout=30s`, リクエストベース課金（`--cpu-throttling`） | アイドル時 0 円。`max-instances=1` を第 1 の壁にして想定外アクセスによる課金爆発を物理的に防ぐ。常時 CPU 割り当て（`--no-cpu-throttling`）は絶対に付けない。 |
| 2 | **Artifact Registry** | `fuwastudy` は **最新 3 世代**、Gen2 関数用の `gcf-artifacts` は **最新 1 世代** のみ保持 | 無料枠はプロジェクト全体合算で 500 MB。両方へクリーンアップポリシーを設定し、`deploy.yml` で `provenance: false` / `sbom: false` にして容量膨張を防ぐ。 |
| 3 | **Secret Manager** | **未破棄（`state!=DESTROYED`）バージョンを常時 6 本以内** | 無料枠は月 6 アクティブバージョンまで（**`DISABLED` も課金対象**）。定常運用は 5 本構成にし、初回用 2 本と更新後の旧バージョンは必ず `destroy` / `delete` する。 |
| 4 | **LINE Messaging API** | 親画面で配信頻度（`daily` / `weekdays` / `weekly` / `off`）を調整 | コミュニケーションプラン無料枠は月 200 通。グループ送信は「グループ参加人数 × 送信回数」で消費するため、3 人グループなら月約 66 回が上限。 |

---

## 2. Step 1: GCP プロジェクト作成 ＆ ¥100 予算アラート＋自動停止キルスイッチ

### 2.1 プロジェクト作成と API 有効化

1. GCP コンソールで新しいプロジェクトを作成します（例: プロジェクト ID `fuwastudy-prod-xxxx`）。
2. 請求先アカウントを紐付けます。
3. Cloud Shell またはローカルの `gcloud` CLI でプロジェクトを切り替え、必要な API をまとめて有効化します。

```bash
export PROJECT_ID="<YOUR_GCP_PROJECT_ID>"
export REGION="asia-northeast1"
export RUN_SERVICE="fuwastudy"

gcloud config set project "${PROJECT_ID}"

gcloud services enable \
  run.googleapis.com \
  artifactregistry.googleapis.com \
  secretmanager.googleapis.com \
  cloudscheduler.googleapis.com \
  iam.googleapis.com \
  iamcredentials.googleapis.com \
  sts.googleapis.com \
  pubsub.googleapis.com \
  cloudfunctions.googleapis.com \
  cloudbuild.googleapis.com \
  eventarc.googleapis.com \
  billingbudgets.googleapis.com
```

### 2.2 重要：予算アラートの限界と「2 段構え」の理由

> [!IMPORTANT]
> - **GCP の予算アラート単体はメール通知のみで、課金やサービスを自動停止しません。**
> - 予算アラートからの Pub/Sub 通知は請求データの集計遅延により、**数分〜数時間（場合によっては最大 24 時間近く）遅れる**ことがあります。
> - そのため、以下 2 段構えの安全設計を採用します。
>   - **第 1 の壁（即時・物理制限）**: Cloud Run に `--max-instances=1`・`--concurrency=40`・`--cpu=1`・`--memory=256Mi` を固定し、短時間のスパイクでも高額課金にならない上限を張る。
>   - **第 2 の壁（自動停止キルスイッチ）**: 予算 ¥100 の 90%（¥90）到達を Pub/Sub で検知したら、小型 Cloud Run Function が **`fuwastudy` の `allUsers`（`roles/run.invoker`）を自動削除**して外部リクエストを即時遮断する。
> - **なぜ「請求アカウント切断」ではなく「`allUsers` 削除」なのか**: プロジェクトの請求アカウントを切断するとプロジェクト内の全リソースが強制停止・削除対象となり復旧が非常に重くなります。`allUsers` 削除であれば Neon DB・R2 の学習データは一切消えず、翌月または原因確認後に **1 コマンドで安全に復旧**できます。
> - **自動デプロイとの衝突防止**: `.github/workflows/deploy.yml` は `--allow-unauthenticated` を付与しない設計であり、さらに `DEPLOY_SA` にも IAM 変更権限（`roles/run.admin`）を持たせません。キルスイッチで非公開停止中に `main` へマージされても、意図せず再公開されることはありません。

### 2.3 Pub/Sub トピックと ¥100 予算アラート作成

1. 予算通知を受け取る Pub/Sub トピックを作成します。

```bash
gcloud pubsub topics create fuwastudy-budget-alerts --project="${PROJECT_ID}"
```

2. GCP コンソールの **お支払い → 予算とアラート → 予算を作成** を開きます。
   - **名前**: `fuwastudy-monthly-100jpy`
   - **範囲**: 対象プロジェクトを `fuwastudy` のプロジェクトのみに絞る
   - **クレジット（割引・プロモーション等）**:
     - 無料トライアルクレジット（$300 等）消化中でも消費額を検知したい場合は「割引とプロモーション」のチェックを外してください（チェックを入れたままだとクレジット相殺中は `costAmount` が ¥0 扱いになります）。実請求のみ ¥100 で止めたい場合はチェックを残します。
   - **金額**: 指定した金額 = **¥100**（通貨が JPY の場合。USD 請求の場合は `$1`）
   - **しきい値ルール**:
     - `50%`（実績）
     - `90%`（実績）← キルスイッチ発動ライン
     - `100%`（実績）
   - **通知の管理**:
     - 「予算の請求先アカウント管理者とユーザーにメールでアラートを送信」にチェック
     - **「Pub/Sub トピックをこの予算に接続」** にチェックし、先ほど作った `fuwastudy-budget-alerts` を選択
3. **完了** をクリックして保存します。

### 2.4 自動停止キルスイッチ（Cloud Run Function 第 2 世代）の作成

1. キルスイッチ専用の最小権限サービスアカウントを作成します。

```bash
gcloud iam service-accounts create fuwastudy-budget-killer \
  --display-name="FuwaStudy Budget Kill Switch" \
  --project="${PROJECT_ID}"

export KILLER_SA="fuwastudy-budget-killer@${PROJECT_ID}.iam.gserviceaccount.com"
```

2. キルスイッチ SA に必要最小限の権限（Cloud Run IAM ポリシー読取・更新カスタムロール＋Eventarc 受信権限）を付与します。

```bash
gcloud iam roles create fuwastudyRunIamRevoker \
  --project="${PROJECT_ID}" \
  --title="FuwaStudy Cloud Run IAM Revoker" \
  --description="Read and update Cloud Run IAM policy only for budget kill switch" \
  --permissions="run.services.getIamPolicy,run.services.setIamPolicy"

gcloud projects add-iam-policy-binding "${PROJECT_ID}" \
  --member="serviceAccount:${KILLER_SA}" \
  --role="projects/${PROJECT_ID}/roles/fuwastudyRunIamRevoker"

gcloud projects add-iam-policy-binding "${PROJECT_ID}" \
  --member="serviceAccount:${KILLER_SA}" \
  --role="roles/eventarc.eventReceiver"
```

> [!TIP]
> Step 5（6.1）の初回デプロイで Cloud Run サービス `fuwastudy` が作成されたあとは、プロジェクト単位の `fuwastudyRunIamRevoker` バインディングを外して `fuwastudy` サービス単体（`gcloud run services add-iam-policy-binding fuwastudy ...`）に絞ることもできます。

3. 作業ディレクトリ（リポジトリ外の任意フォルダ、例: `/tmp/fuwastudy-budget-killer`）に以下の 2 ファイルを作成します。

**`requirements.txt`**

```text
functions-framework==3.*
google-auth==2.*
requests==2.*
```

**`main.py`**

```python
import base64
import json
import os
import functions_framework
import google.auth
from google.auth.transport.requests import Request
import requests

PROJECT_ID = os.environ["TARGET_PROJECT_ID"]
REGION = os.environ.get("TARGET_REGION", "asia-northeast1")
SERVICE_NAME = os.environ["TARGET_RUN_SERVICE"]
THRESHOLD_RATIO = float(os.environ.get("STOP_THRESHOLD_RATIO", "0.9"))


@functions_framework.cloud_event
def stop_public_access_on_budget(cloud_event):
    encoded = cloud_event.data.get("message", {}).get("data", "")
    if not encoded:
        print("Empty Pub/Sub message; skipping.")
        return

    payload = json.loads(base64.b64decode(encoded).decode("utf-8"))
    cost_amount = float(payload.get("costAmount") or 0)
    budget_amount = float(payload.get("budgetAmount") or 0)
    print(f"Budget alert received: cost={cost_amount}, budget={budget_amount}")

    if budget_amount <= 0 or cost_amount < budget_amount * THRESHOLD_RATIO:
        print("Below stop threshold; keeping current public access.")
        return

    creds, _ = google.auth.default(scopes=["https://www.googleapis.com/auth/cloud-platform"])
    creds.refresh(Request())
    headers = {"Authorization": f"Bearer {creds.token}"}
    resource = f"projects/{PROJECT_ID}/locations/{REGION}/services/{SERVICE_NAME}"
    base_url = f"https://run.googleapis.com/v2/{resource}"

    get_resp = requests.get(f"{base_url}:getIamPolicy", headers=headers, timeout=15)
    if get_resp.status_code == 404:
        print(f"Cloud Run service {SERVICE_NAME} not found yet; skipping.")
        return
    get_resp.raise_for_status()
    policy = get_resp.json()

    changed = False
    updated_bindings = []
    for binding in policy.get("bindings", []):
        if binding.get("role") == "roles/run.invoker":
            members = binding.get("members", [])
            new_members = [m for m in members if m != "allUsers"]
            if len(new_members) != len(members):
                changed = True
            if new_members:
                binding["members"] = new_members
                updated_bindings.append(binding)
        else:
            updated_bindings.append(binding)

    if not changed:
        print("allUsers is already absent from roles/run.invoker; nothing to do.")
        return

    policy["bindings"] = updated_bindings
    set_resp = requests.post(
        f"{base_url}:setIamPolicy",
        headers={**headers, "Content-Type": "application/json"},
        json={"policy": policy, "updateMask": "bindings,etag"},
        timeout=15,
    )
    set_resp.raise_for_status()
    print(f"Revoked allUsers from {resource} due to budget threshold ({cost_amount}/{budget_amount}).")
```

4. Cloud Run Function（第 2 世代）としてデプロイし、Eventarc トリガーから関数自身を呼び出すための `roles/run.invoker` を付与します。

```bash
gcloud functions deploy fuwastudy-budget-killer \
  --gen2 \
  --runtime=python312 \
  --region="${REGION}" \
  --source=/tmp/fuwastudy-budget-killer \
  --entry-point=stop_public_access_on_budget \
  --trigger-topic=fuwastudy-budget-alerts \
  --trigger-service-account="${KILLER_SA}" \
  --service-account="${KILLER_SA}" \
  --max-instances=1 \
  --memory=256Mi \
  --timeout=30s \
  --set-env-vars="TARGET_PROJECT_ID=${PROJECT_ID},TARGET_REGION=${REGION},TARGET_RUN_SERVICE=${RUN_SERVICE},STOP_THRESHOLD_RATIO=0.9" \
  --project="${PROJECT_ID}"

gcloud run services add-iam-policy-binding fuwastudy-budget-killer \
  --project="${PROJECT_ID}" \
  --region="${REGION}" \
  --member="serviceAccount:${KILLER_SA}" \
  --role="roles/run.invoker"
```

> [!NOTE]
> - 新規 GCP プロジェクトでは Cloud Build の初回ビルド時にデフォルト Compute SA の権限不足エラーが出ることがあります。その場合は `gcloud services enable compute.googleapis.com` を実行し、コンソール指示に従ってビルド用 SA へ `roles/cloudbuild.builds.builder`（または `roles/logging.logWriter`・`roles/artifactregistry.writer`・`roles/storage.objectViewer`）を付与してから再実行してください。
> - Pub/Sub トリガーの初回デプロイやイベント配信で Pub/Sub サービスエージェントの権限エラーが出る場合は、`PROJECT_NUMBER=$(gcloud projects describe "${PROJECT_ID}" --format="value(projectNumber)")` を取得し、`service-${PROJECT_NUMBER}@gcp-sa-pubsub.iam.gserviceaccount.com` へ `roles/iam.serviceAccountTokenCreator` を付与してください（`gcloud projects add-iam-policy-binding "${PROJECT_ID}" --member="serviceAccount:service-${PROJECT_NUMBER}@gcp-sa-pubsub.iam.gserviceaccount.com" --role="roles/iam.serviceAccountTokenCreator"`）。サービスエージェント未生成時は先に `gcloud beta services identity create --service=pubsub.googleapis.com --project="${PROJECT_ID}"` を実行します。
> - Gen2 関数は `asia-northeast1` に `gcf-v2-sources-*` GCS バケット（数 KB のソース格納、月数円未満）と `gcf-artifacts` Artifact Registry リポジトリを自動作成します。500 MB 無料枠を超過させないよう、**デプロイ直後に `gcf-artifacts` へ最新 1 世代のみのクリーンアップポリシーを必ず適用**します：

```bash
cat <<'EOF' > /tmp/gcf-ar-cleanup-policy.json
[
  {
    "name": "delete-old-gcf-images",
    "action": { "type": "Delete" },
    "condition": {
      "tagState": "ANY",
      "olderThan": "86400s"
    }
  },
  {
    "name": "keep-latest-1",
    "action": { "type": "Keep" },
    "mostRecentVersions": {
      "keepCount": 1
    }
  }
]
EOF

gcloud artifacts repositories set-cleanup-policies gcf-artifacts \
  --location="${REGION}" \
  --policy=/tmp/gcf-ar-cleanup-policy.json \
  --project="${PROJECT_ID}"
```

### 2.5 キルスイッチの動作テストと 1 コマンド復旧手順

Step 5（6.2）で Cloud Run を初回公開したあと、模擬通知を流して自動停止（未認証アクセスが `403` になること）を確認できます。

```bash
# 動作テスト（¥95 / ¥100 を模擬送信 → allUsers が外れる）
gcloud pubsub topics publish fuwastudy-budget-alerts \
  --project="${PROJECT_ID}" \
  --message='{"budgetDisplayName":"fuwastudy-monthly-100jpy","costAmount":95,"budgetAmount":100,"currencyCode":"JPY"}'

# 10〜20秒ほど待ってから未認証アクセスが 403 になることを確認
curl -i "${SERVICE_URL%/}/api/v1/health"
```

テスト確認後、または翌月に公開を再開するときの **1 コマンド復旧手順**：

```bash
gcloud run services add-iam-policy-binding "${RUN_SERVICE}" \
  --project="${PROJECT_ID}" \
  --region="${REGION}" \
  --member="allUsers" \
  --role="roles/run.invoker"
```

> [!WARNING]
> **実課金で ¥90 到達して停止した「当月中」に再開する場合の注意**:
> GCP 予算アラートはしきい値超過後も約 20〜30 分おきに `costAmount` を含む定期通知を Pub/Sub へ送り続けます。テスト通知後の復旧は上記 1 コマンドだけで問題ありませんが、**実課金で停止した当月中に再開する場合は、原因対処のうえで予算金額（または関数の `STOP_THRESHOLD_RATIO`）を引き上げてから復旧**しないと、次の定期通知で再度 `allUsers` が外れます。

---

## 3. Step 2: Neon PostgreSQL ＋ Cloudflare R2 ＋ LINE Messaging API の準備

### 3.1 Neon PostgreSQL（無料枠）

1. [Neon](https://neon.tech/) で無料プロジェクトを作成します（PostgreSQL 16、リージョンは東京に最も近い `AWS Asia Pacific (Singapore)` 等を選択）。
2. データベース名（例: `fuwastudy`）を確認し、**Direct connection URL（`-pooler` が付かない URL）**に **`?sslmode=require&search_path=public`** を付与した接続文字列 1 本を用意します。
   - 例: `postgres://<USER>:<PASSWORD>@ep-xxxx.ap-southeast-1.aws.neon.tech/fuwastudy?sslmode=require&search_path=public`
   - **重要（`search_path=public` が必須）**: `deploy.yml` の Atlas 本番マイグレーション（`atlas migrate apply --env prod`）は `public.atlas_schema_revisions` テーブルで適用履歴を管理するため、クエリパラメータに `sslmode=require` だけでなく **`search_path=public`** も必ず含めてください（未指定だとマイグレーション適用時にスキーマ未指定エラーになります）。
   - 基本構成（`max-instances=1` の個人・家族アプリ）では、この Direct URL 1 本を **GCP Secret Manager の `DATABASE_URL`** に登録し、Atlas マイグレーションと Cloud Run 実行時 DB の単一ソースとして統一します（PgBouncer トランザクションプール越しだと Atlas のアドバイザリロックが失敗することがあるため Direct URL を使用）。
   - ※将来アクセス増などで実行時のみ Neon の Pooled URL（`-pooler`）を分けたい場合は、同一プロジェクト・同一ブランチ・同一データベースの接続先であることを確認したうえで、マイグレーション用 Direct URL と実行時用 Pooled URL を分離する構成へ拡張してください。

### 3.2 Cloudflare R2（無料枠・非公開バケット）

1. Cloudflare ダッシュボード → **R2 Object Storage** で新しいバケットを作成します（例: `fuwastudy-handwriting`、ロケーションは自動または APAC）。
2. **重要：パブリックアクセス（r2.dev サブドメインやカスタムドメイン公開）は無効のまま**にします。
   - FuwaStudy 本体は非公開バケットを前提に、親画面では認証済み API（`/api/v1/assets/...`）経由、LINE レポート時のみ 30 分有効の AWS SigV4 短命署名付き GET URL を自動生成します（`R2_PUBLIC_BASE_URL` は未設定のまま運用）。
3. **R2 API トークンの管理 → API トークンを作成** を開き、権限を **対象バケット限定の Object Read & Write** に絞って作成します。
4. 取得する値：
   - `R2_ENDPOINT`: `https://<CLOUDFLARE_ACCOUNT_ID>.r2.cloudflarestorage.com`
   - `R2_BUCKET`: 作成したバケット名（例: `fuwastudy-handwriting`）
   - `R2_ACCESS_KEY_ID`
   - `R2_SECRET_ACCESS_KEY`

### 3.3 LINE Messaging API（無料プラン・任意で後から追加可）

1. [LINE Developers](https://developers.line.biz/) でプロバイダーと **Messaging API チャネル** を作成します。
2. **Messaging API 設定** タブで **チャネルアクセストークン（長期）** を発行します（`LINE_CHANNEL_ACCESS_TOKEN`）。
3. チャネル基本設定で「グループトークへの参加を許可する」を有効にし、家族の LINE グループに Bot を招待します。
4. Webhook URL（テスト用の一時エンドポイント等）に届く `join` / `message` イベントの `source.groupId`（`C` で始まる ID）を取得します（`LINE_TARGET_ID`）。
   - ※最初は LINE 未設定のままデプロイしても安全です。未設定時は DB にプレビューが保存され、親画面の「LINEレポートプレビュー」で確認できます。

### 3.4 取得値の配置先まとめ

| 項目 | 機密性 | 配置先 | 用途 |
|---|---|---|---|
| Neon Direct 接続 URL（`?sslmode=require&search_path=public` 付き） | 機密 | Secret Manager: `DATABASE_URL` | Atlas マイグレーション＆Cloud Run アプリ本体の DB 接続（単一ソース・同一バージョン固定） |
| `R2_ENDPOINT` / `R2_BUCKET` | 非機密 | GitHub Repository Variable | R2 バケット接続先 |
| `R2_ACCESS_KEY_ID` / `R2_SECRET_ACCESS_KEY` | 機密 | Secret Manager | R2 署名認証 |
| `LINE_CHANNEL_ACCESS_TOKEN` / `LINE_TARGET_ID` | 機密 | Secret Manager | 家族 LINE グループ送信 |
| `BOOTSTRAP_FAMILY_EMAIL` / `BOOTSTRAP_CHILD_NAME` | 非機密 | GitHub Repository Variable | 初回ログイン用メールアドレス・子ども初期名 |
| `BOOTSTRAP_FAMILY_PASSWORD` / `BOOTSTRAP_PARENT_PIN` | 機密（初回のみ） | Secret Manager（初回後削除） | 初回アカウント作成時のみ使用 |

---

## 4. Step 3: Artifact Registry（最新 3 世代）＆ Secret Manager（6 本以内構成）

### 4.1 Artifact Registry リポジトリ作成と 3 世代クリーンアップポリシー

```bash
export AR_REPO="fuwastudy"

gcloud artifacts repositories create "${AR_REPO}" \
  --repository-format=docker \
  --location="${REGION}" \
  --description="FuwaStudy container images" \
  --project="${PROJECT_ID}"
```

最新 3 世代のみ残して 24 時間以上経過した古いイメージを自動削除するポリシーを適用します（500 MB 無料枠維持に必須）。

```bash
cat <<'EOF' > /tmp/ar-cleanup-policy.json
[
  {
    "name": "delete-old-images",
    "action": { "type": "Delete" },
    "condition": {
      "tagState": "ANY",
      "olderThan": "86400s"
    }
  },
  {
    "name": "keep-latest-3",
    "action": { "type": "Keep" },
    "mostRecentVersions": {
      "keepCount": 3
    }
  }
]
EOF

gcloud artifacts repositories set-cleanup-policies "${AR_REPO}" \
  --location="${REGION}" \
  --policy=/tmp/ar-cleanup-policy.json \
  --project="${PROJECT_ID}"
```

### 4.2 ランタイム用サービスアカウント作成

Cloud Run コンテナ実行専用の最小権限 SA を作成します（デプロイ用 SA とは分離します）。

```bash
gcloud iam service-accounts create fuwastudy-runtime \
  --display-name="FuwaStudy Cloud Run Runtime" \
  --project="${PROJECT_ID}"

export RUNTIME_SA="fuwastudy-runtime@${PROJECT_ID}.iam.gserviceaccount.com"
```

### 4.3 Secret Manager（無料枠 6 アクティブバージョン以内構成）

Secret Manager の無料枠は **月 6 アクティブバージョン** です。定常運用は **5 本** に収まる設計です。

| フェーズ | Secret Manager に登録するシークレット | 本数 | 無料枠 (6本) |
|---|---|---|---|
| **初回セットアップ（推奨パターン A）** | `DATABASE_URL`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `BOOTSTRAP_FAMILY_PASSWORD`, `BOOTSTRAP_PARENT_PIN` | **5 本** | 枠内（0円） |
| **Step 6 完了後（定常運用）** | `DATABASE_URL`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `LINE_CHANNEL_ACCESS_TOKEN`, `LINE_TARGET_ID` | **5 本** | 枠内（0円） |

> [!NOTE]
> - 初回から LINE も同時に試したい場合は、一時的に 7 本登録して初回ログイン直後に `BOOTSTRAP_*` 2 本を破棄することも可能です（`deploy.yml` は 6 本超過時に警告を表示しつつ継続します）。完全 0 円を厳守する場合は **パターン A（初回 5 本 → Step 6 で `BOOTSTRAP_*` 削除 → LINE 2 本追加で定常 5 本）** を推奨します。
> - **重要**：Secret Manager の無料枠は `ENABLED` だけでなく **`DISABLED`（無効化）状態のバージョンも課金対象**（`state!=DESTROYED` のすべてがカウント）です。値を更新したときは旧バージョンを必ず `gcloud secrets versions destroy` で破棄してください（`DATABASE_URL` はマイグレーション済みバージョン番号へ固定デプロイされるため、新バージョン追加後に **先に `Deploy to Cloud Run` を実行して新バージョンへ切り替えてから** 旧バージョンを破棄します）。

シェル履歴に平文を残さない対話入力コマンド（パターン A の 5 本）：

```bash
create_secret_prompt() {
  local name="$1"
  local value
  read -r -s -p "Enter value for ${name}: " value
  echo ""
  gcloud secrets create "${name}" \
    --replication-policy="automatic" \
    --project="${PROJECT_ID}"
  printf '%s' "${value}" | gcloud secrets versions add "${name}" \
    --data-file=- \
    --project="${PROJECT_ID}"
  gcloud secrets add-iam-policy-binding "${name}" \
    --member="serviceAccount:${RUNTIME_SA}" \
    --role="roles/secretmanager.secretAccessor" \
    --project="${PROJECT_ID}"
  unset value
}

create_secret_prompt "DATABASE_URL"
create_secret_prompt "R2_ACCESS_KEY_ID"
create_secret_prompt "R2_SECRET_ACCESS_KEY"
create_secret_prompt "BOOTSTRAP_FAMILY_PASSWORD"
create_secret_prompt "BOOTSTRAP_PARENT_PIN"
```

※ コンソール UI から登録する場合も、シークレット名を上記と**完全一致**させ、各シークレットの「権限」タブから `${RUNTIME_SA}` に `Secret Manager のシークレット アクセサー` を付与してください（`DATABASE_URL` のみ Step 4 の 5.1 で `${DEPLOY_SA}` にも単体付与します）。

---

## 5. Step 4: Workload Identity Federation（WIF）＆ GitHub 設定

JSON サービスアカウント鍵ファイルは一切発行せず、GitHub OIDC トークンで認証します。Public リポジトリのため、GitHub `production` Environment（`main` ブランチ限定）と WIF 属性条件（リポジトリ・`main` ブランチ・`deploy.yml` ワークフロー固定）を組み合わせて保護します。

### 5.1 デプロイ用サービスアカウント作成と最小権限付与

`DEPLOY_SA` には IAM ポリシー変更権限を含む `roles/run.admin` を**付与しません**。`roles/run.developer`（デプロイ専用・IAM 変更不可）と `roles/run.invoker`（未公開時の `/api/v1/health` スモーク検証専用）の最小ペアにすることで、万が一 CD 経路が誤操作・侵害されてもキルスイッチによる非公開停止を破壊できない構造にします。

```bash
gcloud iam service-accounts create fuwastudy-deployer \
  --display-name="FuwaStudy GitHub Actions Deployer" \
  --project="${PROJECT_ID}"

export DEPLOY_SA="fuwastudy-deployer@${PROJECT_ID}.iam.gserviceaccount.com"

# 1. Artifact Registry（対象リポジトリ単位）へのイメージ push 権限
gcloud artifacts repositories add-iam-policy-binding "${AR_REPO}" \
  --location="${REGION}" \
  --member="serviceAccount:${DEPLOY_SA}" \
  --role="roles/artifactregistry.writer" \
  --project="${PROJECT_ID}"

# 2. Cloud Run デプロイ専用権限（IAM ポリシー変更権限なし）
gcloud projects add-iam-policy-binding "${PROJECT_ID}" \
  --member="serviceAccount:${DEPLOY_SA}" \
  --role="roles/run.developer"

# 3. 未公開・キルスイッチ停止中の /api/v1/health 認証付きスモーク検証用権限
gcloud projects add-iam-policy-binding "${PROJECT_ID}" \
  --member="serviceAccount:${DEPLOY_SA}" \
  --role="roles/run.invoker"

# 4. ランタイム SA（対象 SA 単体）を Cloud Run へ割り当てる権限
gcloud iam service-accounts add-iam-policy-binding "${RUNTIME_SA}" \
  --member="serviceAccount:${DEPLOY_SA}" \
  --role="roles/iam.serviceAccountUser" \
  --project="${PROJECT_ID}"

# 5. Secret Manager のバージョン状態チェック（全シークレットのメタデータ閲覧のみ・平文は読めない）
gcloud projects add-iam-policy-binding "${PROJECT_ID}" \
  --member="serviceAccount:${DEPLOY_SA}" \
  --role="roles/secretmanager.viewer"

# 6. Atlas 本番マイグレーション用に DATABASE_URL シークレット単体のみ読取権限を付与
#    （プロジェクト全体には付与せず、R2 / LINE / BOOTSTRAP シークレットの平文は読めない最小権限）
gcloud secrets add-iam-policy-binding DATABASE_URL \
  --member="serviceAccount:${DEPLOY_SA}" \
  --role="roles/secretmanager.secretAccessor" \
  --project="${PROJECT_ID}"
```

> [!TIP]
> 初回デプロイ（6.1）で Cloud Run サービス `fuwastudy` が作成されたあとは、`roles/run.invoker` をプロジェクト単位から外して `fuwastudy` サービス単体へ絞ることもできます。

### 5.2 GitHub Environment（`production`）作成 ＆ WIF プロバイダー設定

1. GitHub リポジトリの **Settings → Environments → New environment** で名前を **`production`** として作成します。
   - **Deployment branches and tags**: **Selected branches and tags** を選び、ブランチパターン **`main`** のみ許可します（非 `main` ブランチから手動実行しても本番 WIF 認証へ到達できなくなります）。
   - ※シークレットは GCP Secret Manager に一元化するため、GitHub Environment Secrets（旧 `NEON_DATABASE_URL` 等）の登録は不要です。

2. GCP 側で WIF プール・OIDC プロバイダーを作成し、`deploy.yml`（`refs/heads/main`）かつ `production` Environment のみに厳格固定します。

   GitHub の不変 subject（`use_immutable_subject: true`）が有効なリポジトリでは OIDC の `sub` クレームが数値 ID ベースになり、従来の `subject/repo:<owner>/<repo>:environment:production` 指定では一致しません。そのため、`assertion.repository_owner_id`・`assertion.repository_id`・`assertion.environment` を含む `attribute-condition` と `principalSet://.../attribute.repository_id/<REPO_ID>` を組み合わせる構成を使います（通常 subject 環境でもそのまま動作し、リポジトリ名変更・再取得による乗っ取り（repo-jacking）耐性も高まります）。

```bash
export PROJECT_NUMBER=$(gcloud projects describe "${PROJECT_ID}" --format="value(projectNumber)")
export GITHUB_REPO="Keita-0025/fuwastudy"
export GITHUB_OWNER_ID=$(gh api "repos/${GITHUB_REPO}" --jq '.owner.id')
export GITHUB_REPO_ID=$(gh api "repos/${GITHUB_REPO}" --jq '.id')
test -n "${GITHUB_OWNER_ID}" && test -n "${GITHUB_REPO_ID}" && echo "GITHUB_OWNER_ID=${GITHUB_OWNER_ID} GITHUB_REPO_ID=${GITHUB_REPO_ID}"

gcloud iam workload-identity-pools create "github-actions" \
  --project="${PROJECT_ID}" \
  --location="global" \
  --display-name="GitHub Actions Pool"

gcloud iam workload-identity-pools providers create-oidc "fuwastudy-github" \
  --project="${PROJECT_ID}" \
  --location="global" \
  --workload-identity-pool="github-actions" \
  --display-name="FuwaStudy GitHub Provider" \
  --issuer-uri="https://token.actions.githubusercontent.com" \
  --attribute-mapping="google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.repository_owner_id=assertion.repository_owner_id,attribute.repository_id=assertion.repository_id,attribute.ref=assertion.ref,attribute.environment=assertion.environment,attribute.job_workflow_ref=assertion.job_workflow_ref" \
  --attribute-condition="assertion.repository_owner_id == '${GITHUB_OWNER_ID}' && assertion.repository_id == '${GITHUB_REPO_ID}' && assertion.repository == '${GITHUB_REPO}' && assertion.ref == 'refs/heads/main' && assertion.environment == 'production' && assertion.job_workflow_ref == '${GITHUB_REPO}/.github/workflows/deploy.yml@refs/heads/main'"

gcloud iam service-accounts add-iam-policy-binding "${DEPLOY_SA}" \
  --project="${PROJECT_ID}" \
  --role="roles/iam.workloadIdentityUser" \
  --member="principalSet://iam.googleapis.com/projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/github-actions/attribute.repository_id/${GITHUB_REPO_ID}"

echo "GCP_WIF_PROVIDER=projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/github-actions/providers/fuwastudy-github"
```

> [!NOTE]
> - `gh` CLI が無い環境（Cloud Shell 等）では `curl -fsSL "https://api.github.com/repos/${GITHUB_REPO}" | jq -r '.owner.id, .id'` で `GITHUB_OWNER_ID` / `GITHUB_REPO_ID` を取得できます（OIDC クレーム上は文字列のため、`attribute-condition` 内ではシングルクォートで比較します）。
> - `principalSet://.../attribute.repository_id/${GITHUB_REPO_ID}` は `github-actions` プール全体に対してリポジトリ ID 単位で許可するバインディングになるため、`attribute-condition` 側に `assertion.environment == 'production'`・`assertion.ref == 'refs/heads/main'`・`assertion.job_workflow_ref == ...` を必ず含めるとともに、同一プールへ条件の緩い別プロバイダーを追加せず本番デプロイ専用に維持してください。
> - 既存の WIF プロバイダーを旧 `subject/repo:...` 構成から移行する場合は、`gcloud iam workload-identity-pools providers update-oidc "fuwastudy-github" ...` でマッピングと属性条件を更新し、上記の `principalSet://...` バインディングで認証・デプロイ成功を確認したあと、`gcloud iam service-accounts remove-iam-policy-binding "${DEPLOY_SA}" --project="${PROJECT_ID}" --role="roles/iam.workloadIdentityUser" --member="principal://iam.googleapis.com/projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/github-actions/subject/repo:${GITHUB_REPO}:environment:production"` で旧バインディングを削除してください。

### 5.3 GitHub Repository Variables 登録一覧

シークレット（`DATABASE_URL`・R2・LINE・`BOOTSTRAP_*`）はすべて GCP Secret Manager で一元管理するため、GitHub Secrets の登録は不要です。以下の **Repository Variables**（**Settings → Secrets and variables → Actions → Variables**）のみ登録します。

| 変数名 | 必須 | 設定例 | 補足 |
|---|---|---|---|
| `GCP_PROJECT_ID` | 必須 | `fuwastudy-prod-xxxx` | GCP プロジェクト ID |
| `GCP_WIF_PROVIDER` | 必須 | `projects/123456789012/locations/global/workloadIdentityPools/github-actions/providers/fuwastudy-github` | 5.2 の出力値 |
| `GCP_DEPLOY_SA` | 必須 | `fuwastudy-deployer@<PROJECT_ID>.iam.gserviceaccount.com` | デプロイ用 SA |
| `GCP_AR_REPO` | 必須 | `fuwastudy` | Artifact Registry リポジトリ名 |
| `GCP_RUN_SERVICE` | 必須 | `fuwastudy` | Cloud Run サービス名 |
| `GCP_RUNTIME_SA` | 強く推奨（4.3 手順通りなら必須） | `fuwastudy-runtime@<PROJECT_ID>.iam.gserviceaccount.com` | ランタイム専用 SA（未指定時はデフォルト SA になり Secret 読取不可・権限過大の原因になります） |
| `STORAGE_MODE` | 推奨 | `r2` | R2 利用時は `r2`（未指定でも R2 4 要素が揃っていれば `r2`、一部欠損時はデプロイ前にエラー停止）。明示的にローカル保存を使う場合のみ `local` |
| `R2_ENDPOINT` | R2 利用時必須 | `https://<ACCOUNT_ID>.r2.cloudflarestorage.com` | Cloudflare R2 エンドポイント |
| `R2_BUCKET` | R2 利用時必須 | `fuwastudy-handwriting` | 非公開 R2 バケット名 |
| `BOOTSTRAP_FAMILY_EMAIL` | 初回必須 | `family@example.com` | 初回ログイン用メールアドレス（`BOOTSTRAP_*` Secret 有効時は必須） |
| `BOOTSTRAP_CHILD_NAME` | 任意 | `ひまり` | 最初の子どもプロフィール表示名 |
| `PUBLIC_BASE_URL` | 初回デプロイ後 | `https://fuwastudy-xxxxxxxx-an.a.run.app` | 初回デプロイで確定した URL（LINE レポート内の親ダッシュボードリンクに使用） |
| `CLOUD_SCHEDULER_AUDIENCE` | Scheduler 設定時 | `https://fuwastudy-xxxxxxxx-an.a.run.app/internal/jobs/daily-line-report` | Cloud Scheduler OIDC 検証の `aud` と完全一致させる |
| `CLOUD_SCHEDULER_SERVICE_ACCOUNT` | Scheduler 設定時 | `fuwastudy-scheduler@<PROJECT_ID>.iam.gserviceaccount.com` | Cloud Scheduler 実行用 SA メールアドレス |

---

## 6. Step 5: 初回デプロイ → 初回公開 → iPad Safari 確認 → Cloud Scheduler

### 6.1 初回デプロイ（手動トリガー）

1. GitHub の **Actions → Deploy to Cloud Run → Run workflow**（ブランチ `main`）を実行します。
2. 以下がすべて成功することを確認します：
   - Secret Manager プリフライト検証（`DATABASE_URL` 有効バージョン特定・R2 4 要素の整合検証・設定漏れの事前検知）
   - コンテナビルド ＆ Artifact Registry push
   - `atlas migrate apply --env prod`（Secret Manager の `DATABASE_URL` 同一バージョンを取得・ログマスクして Neon へマイグレーション適用）
   - Cloud Run デプロイ（マイグレーション済み `DATABASE_URL` バージョン番号へ固定し、非公開状態のまま安全に作成）
   - OIDC トークン付き `GET /api/v1/health` 検証（`status: "ok"`, `db_mode: "postgres"`, `storage_mode` が期待値と一致すること。Cloud Run の Google Front End は予約パス `/healthz` をコンテナへ転送せず 404 を返すため、本番スモーク検証には `/api/v1/health` を使用します）
3. 実行サマリーに表示された **Service URL**（`https://fuwastudy-xxxx-an.a.run.app`）をコピーします。
4. GitHub Repository Variables に `PUBLIC_BASE_URL` としてその URL を登録し、**`Deploy to Cloud Run` を 1 回手動再実行**してアプリへ反映します（6.4 の Cloud Scheduler も続けて設定する場合は、`CLOUD_SCHEDULER_*` とまとめて登録後に再デプロイしても構いません）。

### 6.2 初回 1 回だけの外部公開（`allUsers` 付与）

`deploy.yml` はキルスイッチとの干渉を防ぐため `--allow-unauthenticated` を付与しません。初回のみ以下の 1 コマンド（または GCP コンソールの Cloud Run → セキュリティ →「未認証の呼び出しを許可」）で公開します。

```bash
gcloud run services add-iam-policy-binding "${RUN_SERVICE}" \
  --project="${PROJECT_ID}" \
  --region="${REGION}" \
  --member="allUsers" \
  --role="roles/run.invoker"
```

### 6.3 iPad Safari（PWA）動作確認チェックリスト

1. iPad Safari で `PUBLIC_BASE_URL` を開き、`BOOTSTRAP_FAMILY_EMAIL` と `BOOTSTRAP_FAMILY_PASSWORD` でログインできること。
2. Safari の共有メニュー → **ホーム画面に追加** で PWA アイコンから全画面起動できること。
3. 学習画面を開き、初回タップ後に **音声読み上げ（🔊 / 🐢）** と効果音が鳴ること。
4. 手書き問題を 1 問保存し、親画面（右上 3 秒長押し → `BOOTSTRAP_PARENT_PIN` 入力）の手書きギャラリーに画像が表示されること（R2 保存確認）。
5. 親ダッシュボードの「LINEレポートプレビュー」が表示され、配信頻度設定を変更できること。

### 6.4 Cloud Scheduler（無料枠 3 ジョブのうち 1 ジョブ）設定

1. Cloud Scheduler 専用の最小権限 SA を作成します。

```bash
gcloud iam service-accounts create fuwastudy-scheduler \
  --display-name="FuwaStudy Cloud Scheduler" \
  --project="${PROJECT_ID}"

export SCHEDULER_SA="fuwastudy-scheduler@${PROJECT_ID}.iam.gserviceaccount.com"
export SERVICE_URL="<YOUR_CLOUD_RUN_SERVICE_URL>"
export JOB_URL="${SERVICE_URL%/}/internal/jobs/daily-line-report"
```

> [!TIP]
> `fuwastudy-scheduler` に `roles/run.invoker` を付与しなければ、普段は `allUsers` 経由で Cloud Run に到達したあと Go サーバー側の `platform/oidc.go` が Google OIDC トークン（署名・`iss`・`aud`・`email`・`email_verified`）を厳格検証し、**予算 ¥100 キルスイッチで `allUsers` が外れたときは Cloud Scheduler からの呼び出しも自動で止まります**。

2. GitHub Repository Variables に以下 2 つを登録し、`Deploy to Cloud Run` を手動再実行して Cloud Run へ反映します：
   - `CLOUD_SCHEDULER_AUDIENCE`: `${JOB_URL}`（例: `https://fuwastudy-xxxx-an.a.run.app/internal/jobs/daily-line-report`）
   - `CLOUD_SCHEDULER_SERVICE_ACCOUNT`: `${SCHEDULER_SA}`
3. Cloud Scheduler ジョブを作成します（毎日 20:00 JST に実行。実際の送信有無はアプリ内の配信頻度設定 `daily`/`weekdays`/`weekly`/`off` と冪等キーで制御されます）。

```bash
gcloud scheduler jobs create http fuwastudy-daily-line-report \
  --project="${PROJECT_ID}" \
  --location="${REGION}" \
  --schedule="0 20 * * *" \
  --time-zone="Asia/Tokyo" \
  --uri="${JOB_URL}" \
  --http-method=POST \
  --oidc-service-account-email="${SCHEDULER_SA}" \
  --oidc-token-audience="${JOB_URL}" \
  --attempt-deadline=30s
```

4. 動作確認として手動実行します。

```bash
gcloud scheduler jobs run fuwastudy-daily-line-report \
  --project="${PROJECT_ID}" \
  --location="${REGION}"
```

---

## 7. Step 6: 初回起動後の `BOOTSTRAP_*` 無停止整理と LINE 連携（定常 5 本維持）

6.3 でログインと親 PIN 解除に成功すると、家族アカウントと scrypt ハッシュ済みパスワード／PIN は Neon PostgreSQL に保存されます。以降の起動では `BOOTSTRAP_FAMILY_PASSWORD` と `BOOTSTRAP_PARENT_PIN` は不要です。

別セッションや新しいターミナルで実行する場合は、最初に以下をセットしてください：

```bash
export PROJECT_ID="<YOUR_GCP_PROJECT_ID>"
export REGION="asia-northeast1"
export RUN_SERVICE="fuwastudy"
export RUNTIME_SA="fuwastudy-runtime@${PROJECT_ID}.iam.gserviceaccount.com"
```

### 7.1 稼働中 Cloud Run から参照を外してから `BOOTSTRAP_*` シークレットを削除

先にシークレットを削除するとコールドスタート時にコンテナ起動失敗（サービス断）になるため、**必ず先に Cloud Run サービスからシークレット参照を外してから**削除します。

```bash
gcloud run services update "${RUN_SERVICE}" \
  --project="${PROJECT_ID}" \
  --region="${REGION}" \
  --remove-secrets=BOOTSTRAP_FAMILY_PASSWORD,BOOTSTRAP_PARENT_PIN

gcloud secrets delete BOOTSTRAP_FAMILY_PASSWORD --project="${PROJECT_ID}" --quiet
gcloud secrets delete BOOTSTRAP_PARENT_PIN --project="${PROJECT_ID}" --quiet
```

（任意）GitHub Repository Variables の `BOOTSTRAP_FAMILY_EMAIL`・`BOOTSTRAP_CHILD_NAME` も不要であれば削除して構いません。

### 7.2 LINE シークレット 2 本を登録（パターン A の仕上げ）

```bash
for name in LINE_CHANNEL_ACCESS_TOKEN LINE_TARGET_ID; do
  read -r -s -p "Enter value for ${name}: " value
  echo ""
  gcloud secrets create "${name}" \
    --replication-policy="automatic" \
    --project="${PROJECT_ID}"
  printf '%s' "${value}" | gcloud secrets versions add "${name}" \
    --data-file=- \
    --project="${PROJECT_ID}"
  gcloud secrets add-iam-policy-binding "${name}" \
    --member="serviceAccount:${RUNTIME_SA}" \
    --role="roles/secretmanager.secretAccessor" \
    --project="${PROJECT_ID}"
  unset value
done
```

### 7.3 再デプロイして 5 本構成を反映 ＆ 無料枠確認

GitHub の **Actions → Deploy to Cloud Run → Run workflow** を 1 回実行すると、`deploy.yml` が有効なシークレット 5 本（`DATABASE_URL`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `LINE_CHANNEL_ACCESS_TOKEN`, `LINE_TARGET_ID`）のみを自動検出し、`/api/v1/health` で `line_mode: "line"` まで確認します。

最後に未破棄（`state!=DESTROYED`）バージョン総数が 6 本以内であることを確認します：

```bash
total=0
for s in $(gcloud secrets list --project="${PROJECT_ID}" --format="value(name.basename())"); do
  cnt=$(gcloud secrets versions list "${s}" --project="${PROJECT_ID}" --filter="state!=DESTROYED" --format="value(name)" | wc -l)
  echo "${s}: ${cnt} active version(s)"
  total=$((total + cnt))
done
echo "Total active (non-DESTROYED) versions: ${total} / 6"
```

---

## トラブルシューティング

| 症状 | 原因と確認ポイント |
|---|---|
| `push` 時にデプロイがスキップされる | 必須 5 変数（`GCP_PROJECT_ID`, `GCP_WIF_PROVIDER`, `GCP_DEPLOY_SA`, `GCP_AR_REPO`, `GCP_RUN_SERVICE`）のいずれかが未設定です。Actions のサマリーに不足変数名が表示されます。 |
| WIF 認証で `Permission denied` / `unauthorized_client` | 5.2 の GitHub `production` Environment が作成されているか、プロバイダーの属性条件（`repository_owner_id` / `repository_id` / `repository` / `ref` / `environment` / `job_workflow_ref`）と `roles/iam.workloadIdentityUser` の `member`（`principalSet://.../attribute.repository_id/<REPO_ID>`。旧 `subject/repo:...:environment:production` は `use_immutable_subject: true` 環境で不一致になります）および数値の `PROJECT_NUMBER` が正しいか確認してください。 |
| `/api/v1/health` スモーク検証が `403 Forbidden` | 5.1 で `DEPLOY_SA` に `roles/run.invoker` が付与されているか確認してください（`roles/run.developer` 単体には呼び出し権限が含まれません）。なお `/healthz` は Cloud Run の Google Front End（GFE）の予約パスのため 404 を返します（手動確認も含め `/api/v1/health` を使用してください）。 |
| `atlas migrate apply` が権限エラー・ロック待機・接続エラー・スキーマ未指定エラーになる | 5.1 の手順 6 で `DEPLOY_SA` に `DATABASE_URL` シークレット単体の `roles/secretmanager.secretAccessor` が付与されているか、かつ Secret Manager の `DATABASE_URL` に `-pooler` 付きのプーリング URL ではなく **`?sslmode=require&search_path=public` 付きの Direct connection URL**（Atlas prod マイグレーションが `public.atlas_schema_revisions` を参照するため `search_path=public` が必須）が入っているか確認してください。 |
| R2 プリフライトや `/api/v1/health` の `storage_mode` 検証で失敗する | `STORAGE_MODE=r2` または未指定で R2 設定の一部のみが入っている場合は失敗します。R2 利用時は 4 要素（変数 `R2_ENDPOINT`・`R2_BUCKET`、Secret Manager `R2_ACCESS_KEY_ID`・`R2_SECRET_ACCESS_KEY` の両方 `ENABLED` かつ空でない値）をすべて揃えてください。ローカル保存を明示的に使う場合は `STORAGE_MODE=local` を設定します。 |
| Cloud Scheduler 実行時に `403 Forbidden` | `CLOUD_SCHEDULER_AUDIENCE` と Cloud Scheduler の `--oidc-token-audience` が 1 文字も違わず一致しているか、`CLOUD_SCHEDULER_SERVICE_ACCOUNT` と `--oidc-service-account-email` が一致しているか確認してください。 |
| アプリにブラウザからアクセスすると `403 Forbidden` | 予算 ¥100 キルスイッチが `allUsers` を削除したか、初回公開（6.2）が未実施です。GCP 請求コンソールで異常課金がないか確認したうえで、2.5 の 1 コマンド復旧（実課金停止の当月内なら予算見直し後）を実行してください。 |
