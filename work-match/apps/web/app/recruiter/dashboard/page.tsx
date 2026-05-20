'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { jobs, type JobPosting } from '@/lib/api';

const STATS = [
  { label: '公開中の求人', labelEn: 'Active Listings', key: 'activeJobs', suffix: '件' },
  { label: '新着応募',     labelEn: 'New Applications', key: 'newApps',   suffix: '件' },
  { label: 'AIショートリスト', labelEn: 'AI Shortlisted', key: 'shortlisted', suffix: '名' },
  { label: '平均マッチスコア', labelEn: 'Avg Match Score', key: 'avgScore', suffix: '%' },
];

export default function RecruiterDashboard() {
  const [myJobs, setMyJobs] = useState<JobPosting[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    jobs.search({ per_page: 5 })
      .then((r) => setMyJobs(r.jobs || []))
      .catch(console.error)
      .finally(() => setLoading(false));
  }, []);

  const stats = { activeJobs: myJobs.length, newApps: 47, shortlisted: 12, avgScore: 73 };

  return (
    <div className="min-h-screen bg-stone-50">
      <nav className="bg-stone-900 text-white px-6 py-4 flex items-center justify-between">
        <Link href="/" className="flex items-center gap-2">
          <span className="w-2 h-2 rounded-full bg-green-400" />
          <span className="font-bold">Work Match</span>
          <span className="text-xs text-stone-400 ml-1">Recruiter</span>
        </Link>
        <div className="flex items-center gap-4 text-sm">
          <Link href="/recruiter/jobs" className="text-stone-300 hover:text-white">求人管理</Link>
          <Link href="/recruiter/candidates" className="text-stone-300 hover:text-white">候補者</Link>
          <Link href="/recruiter/analytics" className="text-stone-300 hover:text-white">分析</Link>
          <button
            onClick={() => { sessionStorage.clear(); window.location.href = '/auth/login'; }}
            className="text-stone-500 hover:text-stone-300 text-xs"
          >
            ログアウト
          </button>
        </div>
      </nav>

      <div className="max-w-6xl mx-auto px-4 py-8">
        <div className="mb-8 flex items-center justify-between">
          <div>
            <h1 className="text-2xl font-bold">採用ダッシュボード</h1>
            <p className="text-stone-500 text-sm mt-1">Recruiter Dashboard</p>
          </div>
          <Link href="/recruiter/jobs/new" className="btn-primary">
            + 求人を掲載
          </Link>
        </div>

        {/* Stats */}
        <div className="grid grid-cols-2 md:grid-cols-4 gap-4 mb-8">
          {STATS.map((s) => (
            <div key={s.key} className="card p-5">
              <div className="text-xs text-stone-400 uppercase tracking-wide mb-1">{s.labelEn}</div>
              <div className="text-3xl font-bold text-stone-900">
                {stats[s.key as keyof typeof stats]}<span className="text-sm font-normal text-stone-400">{s.suffix}</span>
              </div>
              <div className="text-xs text-stone-500 mt-0.5">{s.label}</div>
            </div>
          ))}
        </div>

        <div className="grid md:grid-cols-3 gap-6">
          {/* Job postings */}
          <div className="md:col-span-2 card">
            <div className="px-5 py-4 border-b border-stone-100 flex items-center justify-between">
              <h2 className="font-semibold">掲載中の求人</h2>
              <Link href="/recruiter/jobs" className="text-sm text-stone-400 hover:text-stone-700">管理 →</Link>
            </div>
            {loading ? (
              <div className="p-8 text-center text-stone-400 text-sm animate-pulse">読み込み中...</div>
            ) : myJobs.length === 0 ? (
              <div className="p-8 text-center text-stone-400 text-sm">
                <p className="mb-3">まだ求人がありません</p>
                <Link href="/recruiter/jobs/new" className="btn-primary text-sm inline-flex">
                  最初の求人を掲載する
                </Link>
              </div>
            ) : (
              <ul>
                {myJobs.map((job) => (
                  <li key={job.id} className="px-5 py-4 border-b border-stone-50 last:border-0">
                    <div className="flex items-start justify-between gap-3">
                      <div className="flex-1 min-w-0">
                        <Link href={`/recruiter/jobs/${job.id}`} className="font-medium hover:text-green-700 truncate block">
                          {job.title_ja || job.title}
                        </Link>
                        <div className="text-xs text-stone-400 mt-0.5 flex gap-3">
                          <span>応募 <strong className="text-stone-700">0</strong></span>
                          <span>閲覧 <strong className="text-stone-700">{job.view_count}</strong></span>
                          {job.is_remote && <span className="text-green-600">リモート可</span>}
                        </div>
                      </div>
                      <span className={`text-xs font-medium px-2 py-1 rounded ${job.is_active ? 'bg-green-50 text-green-700' : 'bg-stone-100 text-stone-500'}`}>
                        {job.is_active ? '公開中' : '非公開'}
                      </span>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {/* Quick actions */}
          <div className="space-y-4">
            <div className="card p-5">
              <h3 className="font-semibold text-sm mb-3">クイックアクション</h3>
              <div className="space-y-2">
                {[
                  { label: '新しい求人を掲載', href: '/recruiter/jobs/new', icon: '📋' },
                  { label: '候補者を検索', href: '/recruiter/candidates', icon: '🔍' },
                  { label: 'メッセージ', href: '/recruiter/messages', icon: '💬' },
                  { label: '請求・プラン', href: '/recruiter/billing', icon: '💳' },
                ].map((a) => (
                  <Link
                    key={a.href}
                    href={a.href}
                    className="flex items-center gap-3 px-3 py-2.5 rounded-lg hover:bg-stone-50 text-sm text-stone-700 transition-colors"
                  >
                    <span>{a.icon}</span>
                    <span>{a.label}</span>
                  </Link>
                ))}
              </div>
            </div>

            <div className="card p-5">
              <h3 className="font-semibold text-sm mb-1">AI マッチング</h3>
              <p className="text-xs text-stone-400 mb-3">Claude が候補者を自動スコアリング</p>
              <div className="text-center py-3">
                <div className="text-3xl font-bold text-green-600">73<span className="text-lg">%</span></div>
                <div className="text-xs text-stone-400">平均マッチスコア</div>
              </div>
              <div className="text-xs text-stone-400 border-t pt-3 mt-1">
                前回のバッチより +4pt ↑
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
