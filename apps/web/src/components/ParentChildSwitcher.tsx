import { useEffect, useRef, useState } from 'react';
import {
  MAX_CHILDREN_PER_FAMILY,
  canAddMoreChildren,
  formatLearningDayRule,
  validateChildName,
} from '../domain/childProfiles';
import { THEME_LIST, THEME_PALETTES } from '../lib/themes';
import type { ChildProfile, ThemeId } from '../types/api';

interface ParentChildSwitcherProps {
  childrenList: ChildProfile[];
  activeChildId: string;
  timezone: string;
  dayRolloverHour: number;
  autoFocusAddForm?: boolean;
  onSwitchChild: (childId: string) => Promise<void>;
  onCreateChild: (name: string, themeId: ThemeId) => Promise<void>;
}

export function ParentChildSwitcher({
  childrenList,
  activeChildId,
  timezone,
  dayRolloverHour,
  autoFocusAddForm = false,
  onSwitchChild,
  onCreateChild,
}: ParentChildSwitcherProps) {
  const [newName, setNewName] = useState('');
  const [newTheme, setNewTheme] = useState<ThemeId>('sky');
  const [busy, setBusy] = useState(false);
  const [localError, setLocalError] = useState('');
  const [highlightAddForm, setHighlightAddForm] = useState(false);
  const addNameInputRef = useRef<HTMLInputElement | null>(null);

  const canAddChild = canAddMoreChildren(childrenList.length);

  useEffect(() => {
    if (!autoFocusAddForm || !canAddChild) return;
    setHighlightAddForm(true);
    const input = addNameInputRef.current;
    if (input) {
      input.scrollIntoView?.({ behavior: 'smooth', block: 'center' });
      input.focus();
    }
  }, [autoFocusAddForm, canAddChild]);

  const handleSwitch = async (childId: string) => {
    if (childId === activeChildId || busy) return;
    setBusy(true);
    setLocalError('');
    try {
      await onSwitchChild(childId);
    } catch (err) {
      setLocalError(err instanceof Error ? err.message : '子どもの切り替えに失敗しました');
    } finally {
      setBusy(false);
    }
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (busy || !canAddChild) return;
    const check = validateChildName(newName);
    if (!check.valid) {
      setLocalError(check.error ?? 'お名前を入力してください');
      return;
    }
    setBusy(true);
    setLocalError('');
    try {
      await onCreateChild(check.trimmed, newTheme);
      setNewName('');
      setHighlightAddForm(false);
    } catch (err) {
      setLocalError(err instanceof Error ? err.message : '子どもの追加に失敗しました');
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="font-black text-slate-900 text-base">👧👦 子どもプロフィール切替・追加</h2>
          <p className="text-xs text-slate-500">
            切り替えると、ホーム画面・学習進捗・ご褒美・3層分析が選択中のお子さまに追従します。
          </p>
        </div>
        <span className="px-3 py-1 rounded-full bg-indigo-50 border border-indigo-100 text-indigo-700 text-xs font-bold">
          🕒 {formatLearningDayRule(timezone, dayRolloverHour)}
        </span>
      </div>

      <div className="flex flex-wrap gap-2">
        {childrenList.map((child) => {
          const isActive = child.id === activeChildId;
          const palette = THEME_PALETTES[child.theme_id] ?? THEME_PALETTES.sky;
          return (
            <button
              key={child.id}
              type="button"
              disabled={busy}
              onClick={() => void handleSwitch(child.id)}
              className={`px-4 py-2 rounded-xl border text-sm font-bold flex items-center gap-2 transition cursor-pointer ${
                isActive
                  ? 'bg-indigo-600 text-white border-indigo-600 shadow-sm'
                  : 'bg-slate-50 text-slate-800 border-slate-200 hover:bg-slate-100'
              }`}
            >
              <span>{child.name}</span>
              <span
                className={`px-2 py-0.5 rounded-full text-xs ${
                  isActive ? 'bg-white/20 text-white' : 'bg-white text-slate-600 border'
                }`}
              >
                {palette.name}
              </span>
              {isActive && <span className="text-xs">✓</span>}
            </button>
          );
        })}
      </div>

      <form
        onSubmit={(e) => void handleCreate(e)}
        className={`flex flex-wrap items-center gap-2 rounded-xl transition ${
          highlightAddForm ? 'p-2.5 bg-indigo-50/70 ring-2 ring-indigo-400' : ''
        }`}
      >
        <input
          ref={addNameInputRef}
          type="text"
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="追加するお子さまの名前（例：そうた）"
          maxLength={40}
          disabled={busy || !canAddChild}
          className="flex-1 min-w-48 px-3 py-2 rounded-xl border border-slate-300 bg-white text-sm"
        />
        <select
          aria-label="初期テーマ"
          value={newTheme}
          onChange={(e) => setNewTheme(e.target.value as ThemeId)}
          disabled={busy || !canAddChild}
          className="px-3 py-2 rounded-xl border border-slate-300 text-sm font-bold bg-white"
        >
          {THEME_LIST.map((theme) => (
            <option key={theme.id} value={theme.id}>
              初期テーマ：{theme.name}（{theme.mascotName}）
            </option>
          ))}
        </select>
        <button
          type="submit"
          disabled={busy || !canAddChild}
          className="px-4 py-2 rounded-xl bg-indigo-600 text-white font-bold text-sm shadow-sm cursor-pointer disabled:opacity-50"
        >
          ＋ 子どもを追加
        </button>
      </form>

      {!canAddChild && (
        <p className="text-xs font-bold text-slate-500">
          登録できるお子さまの上限（{MAX_CHILDREN_PER_FAMILY}人）に達しています。
        </p>
      )}

      {localError && (
        <div className="rounded-xl bg-rose-50 border border-rose-200 px-3 py-2 text-xs font-bold text-rose-700">
          {localError}
        </div>
      )}
    </section>
  );
}
