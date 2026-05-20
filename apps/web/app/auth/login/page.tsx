'use client';

import { useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';

export default function LoginPage() {
  const router = useRouter();
  const [form, setForm] = useState({ email: '', password: '', totp_code: '' });
  const [error, setError] = useState('');
  const [needsTOTP, setNeedsTOTP] = useState(false);
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);

    try {
      const res = await fetch(
        `${process.env.NEXT_PUBLIC_API_URL}/v1/auth/login`,
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          body: JSON.stringify(form),
        }
      );
      const data = await res.json();

      if (!res.ok) {
        if (data.error === 'TOTP_REQUIRED') {
          setNeedsTOTP(true);
          setError('');
        } else {
          setError(data.message || 'ログインに失敗しました');
        }
        return;
      }

      // Store access token in memory / sessionStorage
      sessionStorage.setItem('access_token', data.access_token);

      // Redirect by role
      const role = data.user?.role;
      if (role === 'seeker')    router.push('/seeker/dashboard');
      else if (role === 'recruiter') router.push('/recruiter/dashboard');
      else if (role === 'admin')     router.push('/admin/dashboard');
      else router.push('/');

    } catch {
      setError('ネットワークエラーが発生しました。再度お試しください。');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen bg-stone-50 flex items-center justify-center p-4">
      <div className="w-full max-w-md">
        <div className="text-center mb-8">
          <Link href="/" className="inline-flex items-center gap-2">
            <span className="w-2 h-2 rounded-full bg-green-500" />
            <span className="text-xl font-bold">Work Match</span>
          </Link>
          <h1 className="text-2xl font-bold mt-6 mb-1">ログイン</h1>
          <p className="text-stone-500 text-sm">アカウントにサインインしてください</p>
        </div>

        <div className="card p-8">
          <form onSubmit={handleSubmit} className="space-y-4">
            {error && (
              <div className="bg-red-50 border border-red-200 text-red-700 text-sm px-4 py-3 rounded-lg">
                {error}
              </div>
            )}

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
              <label className="label">パスワード</label>
              <input
                type="password"
                className="input"
                placeholder="••••••••••"
                value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
                required
                autoComplete="current-password"
              />
            </div>

            {needsTOTP && (
              <div>
                <label className="label">認証コード (TOTP)</label>
                <input
                  type="text"
                  className="input"
                  placeholder="000000"
                  maxLength={6}
                  pattern="\d{6}"
                  value={form.totp_code}
                  onChange={(e) => setForm({ ...form, totp_code: e.target.value })}
                  autoComplete="one-time-code"
                />
                <p className="text-xs text-stone-400 mt-1">
                  認証アプリに表示されている6桁のコードを入力してください
                </p>
              </div>
            )}

            <div className="flex items-center justify-end">
              <Link href="/auth/forgot-password" className="text-sm text-stone-500 hover:text-stone-900">
                パスワードを忘れた方
              </Link>
            </div>

            <button
              type="submit"
              disabled={loading}
              className="btn-primary w-full py-2.5 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {loading ? 'ログイン中...' : 'ログイン'}
            </button>
          </form>

          <div className="mt-6 text-center text-sm text-stone-500">
            アカウントをお持ちでない方は{' '}
            <Link href="/auth/register" className="text-stone-900 font-medium hover:underline">
              新規登録
            </Link>
          </div>
        </div>
      </div>
    </div>
  );
}
