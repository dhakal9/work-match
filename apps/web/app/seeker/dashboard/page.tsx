'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { seekers, type SeekerProfile, type Recommendation } from '@/lib/api';

export default function SeekerDashboard() {
  const [profile, setProfile] = useState<SeekerProfile | null>(null);
  const [recommendations, setRecommendations] = useState<Recommendation[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    Promise.all([seekers.getMyProfile(), seekers.getRecommendations(10)])
      .then(([p, r]) => {
        setProfile(p);
        setRecommendations(r.recommendations || []);
      })
      .catch(console.error)
      .finally(() => setLoading(false));
  }, []);

  if (loading) {
    return (
      <div className="min-h-screen bg-stone-50 flex items-center justify-center">
        <div className="text-stone-400 text-sm animate-pulse">読み込み中...</div>
      </div>
    );
  }

  const completeness = profile?.profile_completeness ?? 0;

  return (
    <div className="min-h-screen bg-stone-50">
      {/* Top Nav */}
      <nav className="bg-white border-b border-stone-200 px-6 py-4 flex items-center justify-between">
        <Link href="/" className="flex items-center gap-2">
          <span className="w-2 h-2 rounded-full bg-green-500" />
          <span className="font-bold">Work Match</span>
        </Link>
        <div className="flex items-center gap-4 text-sm">
          <Link href="/seeker/profile" className="text-stone-600 hover:text-stone-900">プロフィール</Link>
          <Link href="/seeker/applications" className="text-stone-600 hover:text-stone-900">応募状況</Link>
          <Link href="/jobs" className="text-stone-600 hover:text-stone-900">求人を探す</Link>
          <button
            onClick={() => { sessionStorage.clear(); window.location.href = '/auth/login'; }}
            className="text-stone-400 hover:text-stone-600"
          >
            ログアウト
          </button>
        </div>
      </nav>

      <div className="max-w-5xl mx-auto px-4 py-8">
        {/* Welcome banner */}
        <div className="mb-8">
          <h1 className="text-2xl font-bold">
            おかえりなさい{profile?.name_romaji ? `、${profile.name_romaji}さん` : ''}
          </h1>
          <p className="text-stone-500 text-sm mt-1">あなたのダッシュボード</p>
        </div>

        {/* Profile completeness */}
        {completeness < 80 && (
          <div className="card p-5 mb-6 flex items-center gap-4">
            <div className="flex-1">
              <p className="text-sm font-semibold mb-1">
                プロフィール完成度: {completeness}%
              </p>
              <div className="h-2 bg-stone-100 rounded-full overflow-hidden">
                <div
                  className="h-full bg-green-500 rounded-full transition-all"
                  style={{ width: `${completeness}%` }}
                />
              </div>
              <p className="text-xs text-stone-400 mt-1">
                プロフィールを完成させると、AIマッチングの精度が上がります
              </p>
            </div>
            <Link href="/seeker/profile" className="btn-primary text-sm whitespace-nowrap">
              編集する
            </Link>
          </div>
        )}

        <div className="grid md:grid-cols-3 gap-4 mb-8">
          {[
            { label: 'おすすめ求人', value: recommendations.length, unit: '件', href: '/seeker/recommendations' },
            { label: '応募中', value: 0, unit: '件', href: '/seeker/applications' },
            { label: 'スカウト', value: 0, unit: '件', href: '/seeker/messages' },
          ].map((stat) => (
            <Link key={stat.label} href={stat.href} className="card p-5 hover:shadow-md transition-shadow">
              <div className="text-3xl font-bold text-stone-900">
                {stat.value}<span className="text-lg text-stone-400 font-normal ml-1">{stat.unit}</span>
              </div>
              <div className="text-sm text-stone-500 mt-1">{stat.label}</div>
            </Link>
          ))}
        </div>

        {/* Recommendations */}
        <div className="card">
          <div className="px-5 py-4 border-b border-stone-100 flex items-center justify-between">
            <h2 className="font-semibold">AIおすすめ求人</h2>
            <Link href="/jobs" className="text-sm text-stone-400 hover:text-stone-700">すべて見る →</Link>
          </div>

          {recommendations.length === 0 ? (
            <div className="p-8 text-center text-stone-400 text-sm">
              <p className="mb-3">まだ推薦求人がありません</p>
              <p className="text-xs">履歴書をアップロードするとAIがマッチする求人を提案します</p>
              <Link href="/seeker/profile" className="btn-primary text-sm mt-4 inline-flex">
                履歴書をアップロード
              </Link>
            </div>
          ) : (
            <ul>
              {recommendations.map((rec) => (
                <li key={rec.job?.id} className="px-5 py-4 border-b border-stone-50 last:border-0 hover:bg-stone-50">
                  <div className="flex items-start justify-between gap-4">
                    <div className="flex-1 min-w-0">
                      <Link
                        href={`/jobs/${rec.job?.id}`}
                        className="font-medium text-stone-900 hover:text-green-700 truncate block"
                      >
                        {rec.job?.title_ja || rec.job?.title}
                      </Link>
                      <div className="text-xs text-stone-400 mt-0.5 flex items-center gap-2">
                        {rec.job?.location_prefecture && <span>{rec.job.location_prefecture}</span>}
                        {rec.job?.salary_min && (
                          <span>¥{(rec.job.salary_min / 10000).toFixed(0)}万〜{rec.job?.salary_max ? (rec.job.salary_max / 10000).toFixed(0) + '万' : ''}</span>
                        )}
                        {rec.job?.is_remote && <span className="text-green-600">リモート可</span>}
                      </div>
                      <div className="flex gap-1 mt-2 flex-wrap">
                        {rec.job?.required_skills?.slice(0, 4).map((s) => (
                          <span key={s} className="text-xs bg-blue-50 text-blue-700 px-2 py-0.5 rounded">{s}</span>
                        ))}
                      </div>
                    </div>
                    <div className="flex-shrink-0 text-right">
                      <div className={`text-lg font-bold ${rec.score >= 80 ? 'text-green-600' : rec.score >= 60 ? 'text-amber-600' : 'text-stone-400'}`}>
                        {rec.score.toFixed(0)}%
                      </div>
                      <div className="text-xs text-stone-400">マッチ</div>
                    </div>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  );
}
