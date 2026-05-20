'use client';

import { useEffect, useState, useCallback } from 'react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { jobs, type JobPosting } from '@/lib/api';

const PREFECTURES = [
  '東京都','大阪府','神奈川県','愛知県','福岡県','北海道',
  '京都府','兵庫県','埼玉県','千葉県',
];

export default function JobsSearchPage() {
  const searchParams = useSearchParams();
  const router = useRouter();

  const [query, setQuery] = useState(searchParams.get('q') || '');
  const [prefecture, setPrefecture] = useState(searchParams.get('prefecture') || '');
  const [visaSponsorship, setVisaSponsorship] = useState(searchParams.get('visa') === 'true');
  const [isRemote, setIsRemote] = useState(searchParams.get('remote') === 'true');
  const [results, setResults] = useState<JobPosting[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);

  const search = useCallback(async (p = 1) => {
    setLoading(true);
    try {
      const res = await jobs.search({
        q: query || undefined,
        prefecture: prefecture || undefined,
        visa_sponsorship: visaSponsorship || undefined,
        is_remote: isRemote || undefined,
        page: p,
        per_page: 20,
        sort: query ? 'relevance' : 'recent',
      });
      setResults(p === 1 ? res.jobs : (prev) => [...prev, ...res.jobs]);
      setTotal(res.total);
      setPage(p);
    } catch (e) {
      console.error(e);
    } finally {
      setLoading(false);
    }
  }, [query, prefecture, visaSponsorship, isRemote]);

  useEffect(() => { search(1); }, []);

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault();
    search(1);
  };

  return (
    <div className="min-h-screen bg-stone-50">
      <nav className="bg-white border-b border-stone-200 px-6 py-4 flex items-center justify-between sticky top-0 z-40">
        <Link href="/" className="flex items-center gap-2">
          <span className="w-2 h-2 rounded-full bg-green-500" />
          <span className="font-bold">Work Match</span>
        </Link>
        <div className="flex gap-3">
          <Link href="/auth/login" className="btn-secondary text-sm">ログイン</Link>
          <Link href="/auth/register" className="btn-primary text-sm">無料登録</Link>
        </div>
      </nav>

      {/* Search header */}
      <div className="bg-stone-900 text-white px-4 py-10">
        <div className="max-w-4xl mx-auto">
          <h1 className="text-2xl font-bold mb-6">求人を探す <span className="text-stone-400 font-normal text-lg">Find Jobs</span></h1>
          <form onSubmit={handleSearch} className="flex flex-col sm:flex-row gap-3">
            <input
              type="text"
              className="flex-1 rounded-lg px-4 py-3 bg-white/10 border border-white/20 text-white placeholder:text-stone-400 focus:outline-none focus:ring-2 focus:ring-green-400 text-sm"
              placeholder="職種・スキル・会社名 (Search jobs...)"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            <select
              className="rounded-lg px-3 py-3 bg-white/10 border border-white/20 text-white focus:outline-none focus:ring-2 focus:ring-green-400 text-sm"
              value={prefecture}
              onChange={(e) => setPrefecture(e.target.value)}
            >
              <option value="">全国 (All regions)</option>
              {PREFECTURES.map((p) => <option key={p} value={p}>{p}</option>)}
            </select>
            <button type="submit" className="btn-primary px-8 py-3 bg-green-600 hover:bg-green-500">
              検索
            </button>
          </form>
          <div className="flex gap-4 mt-4">
            {[
              { label: 'ビザサポートあり', state: visaSponsorship, set: setVisaSponsorship },
              { label: 'リモート可', state: isRemote, set: setIsRemote },
            ].map((f) => (
              <label key={f.label} className="flex items-center gap-2 cursor-pointer text-sm">
                <input
                  type="checkbox"
                  checked={f.state}
                  onChange={(e) => f.set(e.target.checked)}
                  className="rounded"
                />
                <span className="text-stone-300">{f.label}</span>
              </label>
            ))}
          </div>
        </div>
      </div>

      {/* Results */}
      <div className="max-w-4xl mx-auto px-4 py-6">
        <div className="text-sm text-stone-500 mb-4">
          {loading ? '検索中...' : `${total.toLocaleString()} 件の求人が見つかりました`}
        </div>

        <div className="space-y-3">
          {results.map((job) => (
            <div key={job.id} className="card p-5 hover:shadow-md transition-shadow">
              <div className="flex items-start justify-between gap-4">
                <div className="flex-1 min-w-0">
                  <Link href={`/jobs/${job.id}`} className="text-base font-semibold text-stone-900 hover:text-green-700 block">
                    {job.title_ja || job.title}
                  </Link>
                  {job.title_ja && (
                    <div className="text-xs text-stone-400">{job.title}</div>
                  )}
                  <div className="flex flex-wrap items-center gap-3 mt-2 text-xs text-stone-500">
                    {job.location_prefecture && (
                      <span>📍 {job.location_prefecture}{job.location_city ? ` · ${job.location_city}` : ''}</span>
                    )}
                    {job.salary_min && (
                      <span>💴 ¥{(job.salary_min / 10000).toFixed(0)}万
                        {job.salary_max ? `〜¥${(job.salary_max / 10000).toFixed(0)}万` : '〜'}
                      </span>
                    )}
                    {job.is_remote && <span className="text-green-600 font-medium">🏠 リモート可</span>}
                    {job.is_hybrid && <span className="text-blue-600">🔀 ハイブリッド</span>}
                    {job.visa_sponsorship && <span className="text-amber-600">🌏 ビザサポート</span>}
                  </div>
                  <div className="flex flex-wrap gap-1.5 mt-3">
                    {job.required_skills?.slice(0, 5).map((s) => (
                      <span key={s} className="text-xs bg-stone-100 text-stone-600 px-2 py-0.5 rounded">{s}</span>
                    ))}
                  </div>
                </div>
                {job.match_score && (
                  <div className="flex-shrink-0 text-center">
                    <div className={`text-xl font-bold ${job.match_score >= 80 ? 'text-green-600' : job.match_score >= 60 ? 'text-amber-600' : 'text-stone-400'}`}>
                      {job.match_score.toFixed(0)}%
                    </div>
                    <div className="text-xs text-stone-400">マッチ</div>
                  </div>
                )}
              </div>
              <div className="flex items-center justify-between mt-4 pt-3 border-t border-stone-50">
                <span className="text-xs text-stone-400">
                  {new Date(job.created_at).toLocaleDateString('ja-JP')} 掲載
                </span>
                <Link href={`/jobs/${job.id}`} className="btn-primary text-xs py-1.5 px-4">
                  詳細を見る
                </Link>
              </div>
            </div>
          ))}
        </div>

        {/* Load more */}
        {results.length < total && (
          <div className="text-center mt-8">
            <button
              onClick={() => search(page + 1)}
              disabled={loading}
              className="btn-secondary px-8 py-3 disabled:opacity-50"
            >
              {loading ? '読み込み中...' : 'さらに読み込む'}
            </button>
          </div>
        )}

        {!loading && results.length === 0 && (
          <div className="text-center py-16 text-stone-400">
            <p className="text-lg mb-2">求人が見つかりませんでした</p>
            <p className="text-sm">検索条件を変更してお試しください</p>
          </div>
        )}
      </div>
    </div>
  );
}
