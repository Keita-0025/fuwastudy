import {
  type LocalCustomAsset,
  deleteLocalCustomAsset,
  setActiveLocalMascot,
} from '../lib/customAssets';
import type { RealRewardTicket } from '../types/api';

interface ParentSettingsTabProps {
  tickets: RealRewardTicket[];
  newTicketTitle: string;
  newTicketCrowns: number;
  assetKind: 'mascot' | 'sticker';
  assetName: string;
  localAssets: LocalCustomAsset[];
  onNewTicketTitleChange: (value: string) => void;
  onNewTicketCrownsChange: (value: number) => void;
  onAddTicket: () => Promise<void>;
  onRemoveTicket: (id: string) => Promise<void>;
  onAssetKindChange: (value: 'mascot' | 'sticker') => void;
  onAssetNameChange: (value: string) => void;
  onUploadLocalAsset: (e: React.ChangeEvent<HTMLInputElement>) => Promise<void>;
  onLocalAssetsChange: (assets: LocalCustomAsset[]) => void;
  onError: (msg: string) => void;
}

export function ParentSettingsTab({
  tickets,
  newTicketTitle,
  newTicketCrowns,
  assetKind,
  assetName,
  localAssets,
  onNewTicketTitleChange,
  onNewTicketCrownsChange,
  onAddTicket,
  onRemoveTicket,
  onAssetKindChange,
  onAssetNameChange,
  onUploadLocalAsset,
  onLocalAssetsChange,
  onError,
}: ParentSettingsTabProps) {
  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
        <h2 className="font-black text-slate-900">🎟️ リアルご褒美チケット設定</h2>
        <div className="flex flex-col gap-2">
          {tickets.map((t) => (
            <div
              key={t.id}
              className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 border"
            >
              <div>
                <div className="font-bold text-sm">{t.title}</div>
                <div className="text-xs text-slate-500">必要おうかん：{t.required_crowns}こ</div>
              </div>
              <button
                type="button"
                onClick={() => void onRemoveTicket(t.id)}
                className="text-xs font-bold text-rose-600 cursor-pointer"
              >
                削除
              </button>
            </div>
          ))}
        </div>
        <div className="flex flex-wrap gap-2">
          <input
            type="text"
            value={newTicketTitle}
            onChange={(e) => onNewTicketTitleChange(e.target.value)}
            placeholder="例：週末にパフェを食べに行く"
            className="flex-1 min-w-44 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
          <input
            type="number"
            min={1}
            max={100}
            value={newTicketCrowns}
            onChange={(e) => onNewTicketCrownsChange(Number(e.target.value))}
            className="w-20 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
          <button
            type="button"
            onClick={() => void onAddTicket()}
            className="px-4 py-2 rounded-xl bg-indigo-600 text-white font-bold text-sm cursor-pointer"
          >
            追加
          </button>
        </div>
      </section>

      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
        <div>
          <h2 className="font-black text-slate-900">
            🖼️ 端末内カスタムキャラ＆シール登録（サーバー非送信）
          </h2>
          <p className="text-xs text-slate-600 mt-1 leading-relaxed">
            この端末内（IndexedDB）だけに保存され、サーバー送信や他端末同期は行われません。Safari
            のデータ消去や長期間未使用時は消えることがあります（PNG/JPEG/WebP・5MB以下。保存時に長辺512px以下への最適化を試みますが、再エンコード後にサイズが増える場合やデコードに失敗した場合は縮小せず元画像のまま保存されます）。
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <select
            value={assetKind}
            onChange={(e) => onAssetKindChange(e.target.value as 'mascot' | 'sticker')}
            className="px-3 py-2 rounded-xl border border-slate-300 text-sm font-bold"
          >
            <option value="mascot">主役キャラとして使う</option>
            <option value="sticker">シール帳のシールとして使う</option>
          </select>
          <input
            type="text"
            value={assetName}
            onChange={(e) => onAssetNameChange(e.target.value)}
            placeholder="なまえ（例：うちの子キャラ）"
            className="flex-1 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
        </div>

        <label className="inline-flex items-center justify-center px-4 py-3 rounded-xl border-2 border-dashed border-indigo-300 bg-indigo-50/50 text-indigo-700 font-bold text-sm cursor-pointer">
          <span>📁 ローカル画像を選んで端末内に登録</span>
          <input
            type="file"
            accept="image/png,image/jpeg,image/webp"
            onChange={(e) => void onUploadLocalAsset(e)}
            className="hidden"
          />
        </label>

        <div className="flex flex-col gap-2">
          {localAssets.map((asset) => (
            <div
              key={asset.id}
              className="flex items-center justify-between rounded-xl bg-slate-50 p-2.5 border"
            >
              <div className="flex items-center gap-3">
                <img
                  src={asset.dataUrl}
                  alt={asset.name}
                  className="w-12 h-12 rounded-xl object-cover"
                />
                <div>
                  <div className="font-bold text-sm">{asset.name}</div>
                  <div className="text-xs text-slate-500">
                    {asset.kind === 'mascot' ? '主役キャラ' : 'シール'} ・ 端末内保存
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-2">
                {asset.kind === 'mascot' && (
                  <button
                    type="button"
                    onClick={async () => {
                      onError('');
                      try {
                        const updated = await setActiveLocalMascot(asset.active ? null : asset.id);
                        onLocalAssetsChange(updated);
                      } catch (err) {
                        onError(
                          err instanceof Error ? err.message : '端末内設定の更新に失敗しました',
                        );
                      }
                    }}
                    className={`px-3 py-1 rounded-lg text-xs font-bold cursor-pointer ${
                      asset.active ? 'bg-indigo-600 text-white' : 'bg-white border text-slate-700'
                    }`}
                  >
                    {asset.active ? '使用中' : '使う'}
                  </button>
                )}
                <button
                  type="button"
                  onClick={async () => {
                    onError('');
                    try {
                      const updated = await deleteLocalCustomAsset(asset.id);
                      onLocalAssetsChange(updated);
                    } catch (err) {
                      onError(
                        err instanceof Error ? err.message : '端末内画像の削除に失敗しました',
                      );
                    }
                  }}
                  className="text-xs font-bold text-rose-600 cursor-pointer"
                >
                  削除
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
