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
  onRenameChild: (childId: string, name: string) => Promise<void>;
}

export function ParentChildSwitcher({
  childrenList,
  activeChildId,
  timezone,
  dayRolloverHour,
  autoFocusAddForm = false,
  onSwitchChild,
  onCreateChild,
  onRenameChild,
}: ParentChildSwitcherProps) {
  const [newName, setNewName] = useState('');
  const [newTheme, setNewTheme] = useState<ThemeId>('sky');
  const [editingChildId, setEditingChildId] = useState<string | null>(null);
  const [editingName, setEditingName] = useState('');
  const [busy, setBusy] = useState(false);
  const [localError, setLocalError] = useState('');
  const [highlightAddForm, setHighlightAddForm] = useState(false);
  const addNameInputRef = useRef<HTMLInputElement | null>(null);
  const editNameInputRef = useRef<HTMLInputElement | null>(null);
  const renameButtonRefs = useRef<Map<string, HTMLButtonElement | null>>(new Map());
  const restoreFocusChildIdRef = useRef<string | null>(null);
  const inFlightRef = useRef(false);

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

  useEffect(() => {
    if (editingChildId) {
      const input = editNameInputRef.current;
      if (input) {
        input.focus();
        input.select();
      }
      return;
    }
    const targetId = restoreFocusChildIdRef.current;
    if (targetId) {
      restoreFocusChildIdRef.current = null;
      renameButtonRefs.current.get(targetId)?.focus();
    }
  }, [editingChildId]);

  useEffect(() => {
    if (!editingChildId) return;
    if (!childrenList.some((c) => c.id === editingChildId)) {
      restoreFocusChildIdRef.current = null;
      setEditingChildId(null);
      setEditingName('');
    }
  }, [editingChildId, childrenList]);

  const startEditing = (child: ChildProfile) => {
    if (busy || inFlightRef.current) return;
    setLocalError('');
    setEditingChildId(child.id);
    setEditingName(child.name);
  };

  const cancelEditing = () => {
    if (busy || inFlightRef.current) return;
    restoreFocusChildIdRef.current = editingChildId;
    setLocalError('');
    setEditingChildId(null);
    setEditingName('');
  };

  const handleSwitch = async (childId: string) => {
    if (childId === activeChildId || busy || inFlightRef.current) return;
    inFlightRef.current = true;
    setBusy(true);
    setLocalError('');
    try {
      await onSwitchChild(childId);
    } catch (err) {
      setLocalError(err instanceof Error ? err.message : '子どもの切り替えに失敗しました');
    } finally {
      inFlightRef.current = false;
      setBusy(false);
    }
  };

  const handleRenameSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingChildId || busy || inFlightRef.current) return;
    const check = validateChildName(editingName);
    if (!check.valid) {
      setLocalError(check.error ?? 'お子さまのお名前を入力してください');
      return;
    }
    const targetChildId = editingChildId;
    inFlightRef.current = true;
    setBusy(true);
    setLocalError('');
    try {
      await onRenameChild(targetChildId, check.trimmed);
      restoreFocusChildIdRef.current = targetChildId;
      setEditingChildId(null);
      setEditingName('');
    } catch (err) {
      setLocalError(err instanceof Error ? err.message : 'お名前の変更に失敗しました');
    } finally {
      inFlightRef.current = false;
      setBusy(false);
    }
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (busy || inFlightRef.current || !canAddChild) return;
    const check = validateChildName(newName);
    if (!check.valid) {
      setLocalError(check.error ?? 'お名前を入力してください');
      return;
    }
    inFlightRef.current = true;
    setBusy(true);
    setLocalError('');
    try {
      await onCreateChild(check.trimmed, newTheme);
      setNewName('');
      setHighlightAddForm(false);
    } catch (err) {
      setLocalError(err instanceof Error ? err.message : '子どもの追加に失敗しました');
    } finally {
      inFlightRef.current = false;
      setBusy(false);
    }
  };

  return (
    <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="font-black text-slate-900 text-base">
            👧👦 子どもプロフィール切替・名前変更・追加
          </h2>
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
          const isEditing = editingChildId === child.id;
          const palette = THEME_PALETTES[child.theme_id] ?? THEME_PALETTES.sky;

          if (isEditing) {
            return (
              <form
                key={child.id}
                onSubmit={(e) => void handleRenameSubmit(e)}
                className="w-full sm:w-auto max-w-full flex flex-wrap items-center gap-2 rounded-xl border-2 border-indigo-400 bg-indigo-50/70 p-2"
              >
                <input
                  ref={editNameInputRef}
                  type="text"
                  aria-label={`${child.name}の新しい名前`}
                  value={editingName}
                  onChange={(e) => setEditingName(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Escape' && !e.nativeEvent.isComposing && e.keyCode !== 229) {
                      e.preventDefault();
                      cancelEditing();
                    }
                  }}
                  placeholder="新しいお名前（1〜40文字）"
                  disabled={busy}
                  className="flex-1 min-w-[140px] max-w-full px-3 py-1.5 rounded-lg border border-indigo-300 bg-white text-sm text-slate-900"
                />
                <div className="flex items-center gap-1.5 shrink-0">
                  <button
                    type="submit"
                    disabled={busy}
                    className="px-3 py-1.5 rounded-lg bg-indigo-600 text-white text-xs font-bold shadow-sm cursor-pointer disabled:opacity-50 whitespace-nowrap"
                  >
                    保存
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={cancelEditing}
                    className="px-3 py-1.5 rounded-lg bg-white text-slate-700 border border-slate-300 text-xs font-bold cursor-pointer disabled:opacity-50 whitespace-nowrap"
                  >
                    キャンセル
                  </button>
                </div>
              </form>
            );
          }

          return (
            <div
              key={child.id}
              className={`inline-flex max-w-full min-w-0 items-center gap-1 rounded-xl border p-1 transition ${
                isActive
                  ? 'bg-indigo-600 border-indigo-600 shadow-sm'
                  : 'bg-slate-50 border-slate-200'
              }`}
            >
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleSwitch(child.id)}
                className={`px-3 py-1.5 rounded-lg text-sm font-bold flex items-center gap-2 min-w-0 transition cursor-pointer disabled:opacity-60 ${
                  isActive ? 'text-white hover:bg-white/10' : 'text-slate-800 hover:bg-slate-100'
                }`}
              >
                <span className="truncate">{child.name}</span>
                <span
                  className={`shrink-0 px-2 py-0.5 rounded-full text-xs ${
                    isActive ? 'bg-white/20 text-white' : 'bg-white text-slate-600 border'
                  }`}
                >
                  {palette.name}
                </span>
                {isActive && <span className="shrink-0 text-xs">✓</span>}
              </button>
              <button
                ref={(el) => {
                  if (el) {
                    renameButtonRefs.current.set(child.id, el);
                  } else {
                    renameButtonRefs.current.delete(child.id);
                  }
                }}
                type="button"
                disabled={busy}
                aria-label={`${child.name}の名前を変更`}
                onClick={() => startEditing(child)}
                className={`shrink-0 px-2.5 py-1.5 rounded-lg text-xs font-bold transition cursor-pointer disabled:opacity-50 whitespace-nowrap ${
                  isActive
                    ? 'bg-white/15 text-white hover:bg-white/25'
                    : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-100'
                }`}
              >
                名前を変更
              </button>
            </div>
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
        <div
          role="alert"
          className="rounded-xl bg-rose-50 border border-rose-200 px-3 py-2 text-xs font-bold text-rose-700"
        >
          {localError}
        </div>
      )}
    </section>
  );
}
