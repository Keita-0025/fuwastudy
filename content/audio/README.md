# 事前生成音声アセット (`content/audio/`)

FuwaStudy は「日本語＝かわいいキャラ声」「英語＝ネイティブ発音」を事前生成の静的音声ファイルで配信する設計です。

## ディレクトリ構成

- `content/audio/ja/<question_or_skill_id>.wav`: 日本語（VOICEVOX ずんだもん / 四国めたん / 春日部つむぎ等）
- `content/audio/en/<question_or_skill_id>.wav`: 英語ネイティブ発音（OpenAI TTS / Google Cloud TTS / ElevenLabs 等）

## フォールバック動作

該当音声ファイルが未配置の場合、フロントエンドの `apps/web/src/lib/audio.ts` は自動で以下へフォールバックします。
1. `window.speechSynthesis`（日本語はキャラ向けピッチ調整、英語は `en-US` ネイティブ優先）
2. Web Audio API によるキラキラ効果音（ブブー音・不協和音は使用禁止）

## 一括生成スクリプト

```bash
# VOICEVOX Engine をローカル起動（http://127.0.0.1:50021）している場合:
node content/scripts/generate_audio.mjs --lang ja --dry-run
node content/scripts/generate_audio.mjs --lang ja --voicevox-url http://127.0.0.1:50021 --speaker 3

# 英語ネイティブTTS（Google Cloud TTS / OpenAI互換エンドポイント）を使う場合:
TTS_API_URL=... TTS_API_KEY=... node content/scripts/generate_audio.mjs --lang en
```
