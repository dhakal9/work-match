'use client';

import { useState } from 'react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';

export default function RegisterPage() {
  const router = useRouter();
  const params = useSearchParams();
  const defaultRole = (params.get('role') as 'seeker' | 'recruiter') || 'seeker';

  const [form, setForm] = useState({
    email: '', password: '', confirmPassword: '',
    role: defaultRole, locale: 'ja',
  });
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [success, setSuccess] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    if (form.password !== form.confirmPassword) {
      setError('パスワードが一致しません');
      return;
    }
    if (form.password.length < 10) {
      setError('パスワードは10文字以上で設定してください');
      return;
    }

    setLoading(true);
    try {
      const res = await fetch(
        `${process.env.NEXT_PUBLIC_API_URL}/v1/auth/register`,
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            email: form.email,
            password: form.password,
            role: form.role,
            locale: form.locale,
          }),
        }
      );
      const data = await res.json();

      if (!res.ok) {
        if (data.error === 'EMAIL_EXISTS') {
          setError('このメールアドレスはすでに登録されています');
        } else {
          setError(data.message || '登録に失敗しました');
        }
        return;
      }
      setSuccess(true);
    } catch {
      setError('ネットワークエラーが発生しました');
    } finally {
      setLoading(false);
    }
  };

  if (success) {
    return (
      <div className="min-h-screen bg-stone-50 flex items-center justify-center p-4">
        <div className="card p-8 max-w-md w-full text-center">
          <div className="text-4xl mb-4">✉️</div>
          <h2 className="text-xl font-bold mb-2">確認メールを送信しました</h2>
          <p className="text-stone-500 text-sm mb-6">
            {form.email} にメールを送信しました。<br />
            リンクをクリックしてアカウントを有効化してください。
          </p>
          <Link href="/auth/login" className="btn-primary inline-flex">
            ログインページへ
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-stone-50 flex items-center justify-center p-4">
      <div className="w-full max-w-md">
        <div className="text-center mb-8">
          <Link href="/" className="inline-flex items-center gap-2">
            <span className="w-2 h-2 rounded-full bg-green-500" />
            <span className="text-xl font-bold">Work Match</span>
          </Link>
          <h1 className="text-2xl font-bold mt-6 mb-1">アカウント作成</h1>
          <p className="text-stone-500 text-sm">無料で始めましょう</p>
        </div>

        <div className="card p-8">
          <form onSubmit={handleSubmit} className="space-y-4">
            {error && (
              <div className="bg-red-50 border border-red-200 text-red-700 text-sm px-4 py-3 rounded-lg">
                {error}
              </div>
            )}

            {/* Role selector */}
            <div className="grid grid-cols-2 gap-2">
              {(['seeker', 'recruiter'] as const).map((r) => (
                <button
                  key={r}
                  type="button"
                  onClick={() => setForm({ ...form, role: r })}
                  className={`py-2.5 rounded-lg text-sm font-medium border transition-colors ${
                    form.role === r
                      ? 'bg-stone-900 text-white border-stone-900'
                      : 'bg-white text-stone-600 border-stone-200 hover:border-stone-400'
                  }`}
                >
                  {r === 'seeker' ? '求職者' : '採用担当者'}
                </button>
              ))}
            </div>

            <div>
              <label className="label">メールアドレス</label>
              <input
                type="email"
                className="input"
                placeholder="you@example.com"
                value={form.email}
                onChange={(e) => setForm({ ...form, email: e.target.value })}
                required
                autoComplete="email"
              />
            </div>

            <div>
              <label className="label">パスワード（10文字以上）</label>
              <input
                type="password"
                className="input"
                placeholder="••••••••••"
                value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
                required
                minLength={10}
                autoComplete="new-password"
              />
            </div>

            <div>
              <label className="label">パスワード（確認）</label>
              <input
                type="password"
                className="input"
                placeholder="••••••••••"
                value={form.confirmPassword}
                onChange={(e) => setForm({ ...form, confirmPassword: e.target.value })}
                required
                autoComplete="new-password"
              />
            </div>

            <div>
              <label className="label">表示言語</label>
              <select
                className="input"
                value={form.locale}
                onChange={(e) => setForm({ ...form, locale: e.target.value })}
              >
                <option value="ja">日本語</option>
                <option value="en">English</option>
              </select>
            </div>

            <p className="text-xs text-stone-400">
              登録することで
              <Link href="/terms" className="underline">利用規約</Link>
              および
              <Link href="/privacy" className="underline">プライバシーポリシー</Link>
              に同意したものとみなされます。
            </p>

            <button
              type="submit"
              disabled={loading}
              className="btn-primary w-full py-2.5 disabled:opacity-50"
            >
              {loading ? '登録中...' : '無料で登録する'}
            </button>
          </form>

          <div className="mt-6 text-center text-sm text-stone-500">
            すでにアカウントをお持ちの方は{' '}
            <Link href="/auth/login" className="text-stone-900 font-medium hover:underline">
              ログイン
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}
