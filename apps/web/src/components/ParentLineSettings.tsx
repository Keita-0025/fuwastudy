import type { LineReportFrequency, LineReportPreviewResponse } from '../types/api';

const FREQUENCY_OPTIONS: ReadonlyArray<{
  value: LineReportFrequency;
  label: string;
  hint: string;
}> = [
  { value: 'daily', label: '毎日', hint: '毎日決まった時刻に自動配信（目安：1人あたり月30回）' },
  { value: 'weekdays', label: '平日のみ', hint: '月〜金のみ配信（目安：1人あたり月22回）' },
  { value: 'weekly', label: '週1回（日曜）', hint: '日曜のまとめ配信（目安：1人あたり月4〜5回）' },
  { value: 'off', label: 'オフ', hint: '定期配信を停止（手動テスト送信は可能）' },
];

interface ParentLineSettingsProps {
  lineData: LineReportPreviewResponse;
  savingFrequency: boolean;
  sendingTestLine: boolean;
  onChangeFrequency: (frequency: LineReportFrequency) => Promise<void>;
  onSendTestLine: () => Promise<void>;
}

export function ParentLineSettings({
  lineData,
  savingFrequency,
  sendingTestLine,
  onChangeFrequency,
  onSendTestLine,
}: ParentLineSettingsProps) {
  return (
    <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="font-black text-slate-900">
            💬 家族LINEグループ 自動レポート設定＆プレビュー（2層分離）
          </h2>
          <p className="text-xs text-slate-500">
            子どもが覗いても傷つかないポジティブ構成のみを送信し、生データ分析は親PIN保護のこの画面のみに留めます。
          </p>
        </div>
        <button
          type="button"
          disabled={sendingTestLine}
          onClick={() => void onSendTestLine()}
          className="px-5 py-2.5 rounded-xl bg-emerald-600 text-white font-black text-sm shadow cursor-pointer disabled:opacity-60"
        >
          {sendingTestLine
            ? '📤 送信中…'
            : `📤 手動テスト送信（${lineData.preview.delivery_mode}）`}
        </button>
      </div>

      <div className="rounded-2xl bg-slate-50 border border-slate-200 p-4 flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="font-black text-sm text-slate-900">📅 定期レポートの配信頻度</div>
            <p className="text-xs text-slate-500 mt-0.5">
              ※この配信頻度はご家族（登録中のすべてのお子さま）共通の設定です。
            </p>
          </div>
          {savingFrequency && (
            <span className="text-xs font-bold text-indigo-600">設定を保存中…</span>
          )}
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2">
          {FREQUENCY_OPTIONS.map((opt) => {
            const active = lineData.frequency === opt.value;
            return (
              <button
                key={opt.value}
                type="button"
                disabled={savingFrequency}
                aria-pressed={active}
                onClick={() => {
                  if (!active) void onChangeFrequency(opt.value);
                }}
                className={`text-left rounded-xl p-3 border transition cursor-pointer disabled:opacity-60 ${
                  active
                    ? 'bg-indigo-600 text-white border-indigo-600 shadow-sm'
                    : 'bg-white text-slate-800 border-slate-200 hover:border-indigo-300'
                }`}
              >
                <div className="font-black text-sm">{opt.label}</div>
                <div className={`text-xs mt-0.5 ${active ? 'text-indigo-100' : 'text-slate-500'}`}>
                  {opt.hint}
                </div>
              </button>
            );
          })}
        </div>

        <div className="rounded-xl bg-amber-50 border border-amber-200 px-3.5 py-2.5 text-xs text-amber-900 leading-relaxed">
          <strong>💡 LINE無料枠（月200通）の目安：</strong>
          グループ配信は<strong>グループ人数分</strong>の通数を消費します（例：パパ・ママ・祖父母の
          4人グループでは 1回の送信で4通消費）。人数が多いご家庭や兄弟登録がある場合は、
          <strong>「平日のみ」</strong>や<strong>「週1回（日曜）」</strong>
          にすると無料枠内で安心して運用できます。
        </div>
      </div>

      <div className="rounded-2xl bg-[#7494c0]/20 p-5 border border-slate-200 max-w-lg">
        <div className="bg-white rounded-2xl p-4 shadow-sm whitespace-pre-wrap text-sm leading-relaxed font-medium text-slate-800">
          {lineData.preview.message_text}
        </div>
        {lineData.preview.best_handwriting_url && (
          <div className="mt-3 bg-white rounded-2xl p-3 inline-flex flex-col items-center gap-1 shadow-sm">
            <img
              src={lineData.preview.best_handwriting_url}
              alt={lineData.preview.best_handwriting_char}
              className="w-36 h-36 object-contain rounded-xl"
            />
            <span className="text-xs font-bold text-slate-600">
              ✍️ 今日いちばん上手な手書き「{lineData.preview.best_handwriting_char}」
            </span>
          </div>
        )}
      </div>
    </section>
  );
}
