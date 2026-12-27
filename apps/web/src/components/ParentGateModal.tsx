import { useEffect, useState } from 'react';
import type { AuthSession } from '../types/api';

interface ParentGateModalProps {
  session: AuthSession;
  onLogin: (email: string, password: string) => Promise<void>;
  onVerifyPin: (pin: string) => Promise<void>;
  onClose: () => void;
}

export function ParentGateModal({ session, onLogin, onVerifyPin, onClose }: ParentGateModalProps) {
  const [email, setEmail] = useState(session.family_email || '');
  const [password, setPassword] = useState('');
  const [pin, setPin] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && session.authenticated) {
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [session.authenticated, onClose]);

  const handleLoginSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await onLogin(email, password);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'ログインに失敗しました');
    } finally {
      setBusy(false);
    }
  };

  const handlePinSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await onVerifyPin(pin);
    } catch (err) {
      setError(err instanceof Error ? err.message : '親PINが正しくありません');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 bg-slate-900/55 backdrop-blur-sm flex items-center justify-center p-4">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="parent-gate-title"
        className="bg-white rounded-3xl p-6 w-full max-w-md shadow-2xl border-2 border-indigo-100"
      >
        <div className="flex items-center justify-between mb-4">
          <h2 id="parent-gate-title" className="text-lg font-black text-slate-800">
            🔒 パパ・ママ専用ゲート
          </h2>
          {session.authenticated && (
            <button
              type="button"
              onClick={onClose}
              className="text-slate-500 font-bold text-sm cursor-pointer"
            >
              とじる
            </button>
          )}
        </div>

        {!session.authenticated ? (
          <form onSubmit={(e) => void handleLoginSubmit(e)} className="flex flex-col gap-3">
            <p className="text-sm text-slate-600">家族アカウントでログインしてください。</p>
            <input
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="メールアドレス"
              className="px-4 py-3 rounded-xl border border-slate-300 text-slate-800"
            />
            <input
              type="password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="パスワード"
              className="px-4 py-3 rounded-xl border border-slate-300 text-slate-800"
            />
            {error && <p className="text-sm text-rose-600 font-bold">{error}</p>}
            <button
              type="submit"
              disabled={busy}
              className="py-3 rounded-xl bg-indigo-600 text-white font-black cursor-pointer disabled:opacity-50"
            >
              {busy ? '確認中…' : 'ログイン'}
            </button>
          </form>
        ) : (
          <form onSubmit={(e) => void handlePinSubmit(e)} className="flex flex-col gap-3">
            <p className="text-sm text-slate-600">
              親専用アナリティクスと設定を開くため、親PIN（4〜8桁）を入力してください。
            </p>
            <input
              type="password"
              inputMode="numeric"
              required
              minLength={4}
              maxLength={8}
              value={pin}
              onChange={(e) => setPin(e.target.value)}
              placeholder="親PINを入力"
              className="px-4 py-3 rounded-xl border border-slate-300 text-center text-2xl tracking-[0.4em] font-black text-slate-800"
            />
            {error && <p className="text-sm text-rose-600 font-bold">{error}</p>}
            <button
              type="submit"
              disabled={busy || pin.length < 4}
              className="py-3 rounded-xl bg-indigo-600 text-white font-black cursor-pointer disabled:opacity-50"
            >
              {busy ? '認証中…' : '親ダッシュボードを開く'}
            </button>
          </form>
        )}
      </div>
    </div>
  );
}
