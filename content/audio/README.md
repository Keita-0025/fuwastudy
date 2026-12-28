# 事前生成音声アセット (`content/audio/`)

FuwaStudy は「日本語＝選べるやさしいキャラ声 / ボス戦クリア声」「英語＝ネイティブ発音」をコンテンツハッシュベースの静的 MP3 と `manifest.json` で配信する設計です。

## ディレクトリ構成

- `content/audio/manifest.json`: 実在する音声キーの一覧（フロントエンドは起動時に 1 回だけ読み込み、未生成ファイルへの 404 リクエスト・待機を発生させません）
- `content/audio/<voiceId>/<clipKey>.mp3`: 24kHz mono / `-16 LUFS` / `48kbps MP3` に正規化した事前生成クリップ
  - `clipKey` は `normalizeSpeakText(lang, text)` の結果を `SHA-256("<lang>\n<normalizedText>")` した先頭 16 hex 文字（Go と TypeScript で完全一致）

## 対応ボイス一覧

| voiceId | 言語 | 合成元 | 用途 |
| --- | --- | --- | --- |
| `hau` | `ja-JP` | VOICEVOX 雨晴はう (`speaker=10`) | デフォルト（やさしい おねえさん） |
| `tsumugi` | `ja-JP` | VOICEVOX 春日部つむぎ (`speaker=8`) | げんきな おねえさん |
| `metan` | `ja-JP` | VOICEVOX 四国めたん・ノーマル (`speaker=2`) | しっかり おねえさん |
| `zundamon` | `ja-JP` | VOICEVOX ずんだもん・ノーマル (`speaker=3`) | ずんだもん |
| `woman_clear` | `ja-JP` | Google Cloud TTS `ja-JP-Neural2-B` | おんなのひとの こえ / ボス戦クリア声 |
| `en_leda` | `en-US` | Google Cloud TTS `en-US-Chirp3-HD-Leda` | 英語通常読み上げ |
| `en_clear` | `en-US` | Google Cloud TTS `en-US-Neural2-F` | 英語ボス戦クリア声 |

## クレジット表記

VOICEVOX 生成音声を使用するため、アプリ内（ホーム下部フッターおよび親設定の音声カード下部）に以下を表示します。

- `VOICEVOX:雨晴はう・春日部つむぎ・四国めたん・ずんだもん`

## 全セリフ抽出と一括生成手順

前提ツール: Go 1.27+ / Node.js 22+ / `ffmpeg` / （VOICEVOX 利用時）ローカル VOICEVOX Engine / （Google Cloud TTS 利用時）`gcloud auth print-access-token`

```bash
# 1. 全セリフ（静的149問＋全動的候補＋発見復習＋考える選択肢＋固定試聴フレーズ）を確認
cd apps/api
go run ./cmd/audiophrases -content-dir ../../content

# 2. ドライランで対象ボイスと生成件数を確認
cd ../..
node content/scripts/generate_audio.mjs --dry-run

# 3. VOICEVOX ボイスを一括生成（既存スキップ可）
node content/scripts/generate_audio.mjs \
  --voices hau,tsumugi,metan,zundamon \
  --voicevox-url http://127.0.0.1:50021 \
  --skip-existing

# 4. Google Cloud TTS ボイス（無料枠対象ボイスのみ）を一括生成
node content/scripts/generate_audio.mjs \
  --voices woman_clear,en_leda,en_clear \
  --gcp-project <YOUR_GCP_PROJECT_ID> \
  --skip-existing

# 5. 既存の MP3 から manifest.json のみ再生成したい場合
node content/scripts/generate_audio.mjs --manifest-only
```

## フォールバック動作

`manifest.json` に該当クリップが未登録の場合、フロントエンド（`apps/web/src/lib/audio.ts`）は無駄な HTTP リクエストを行わず即座に以下へフォールバックします。
1. 優先順位リスト内の代替ボイス（例: 通常モードは `[選択中ボイス, "woman_clear"]`、ボス戦クリア声 ON 時は `["woman_clear", 選択中ボイス]`）
2. 端末の `window.speechSynthesis`（自然な `pitch: 1.0`）
