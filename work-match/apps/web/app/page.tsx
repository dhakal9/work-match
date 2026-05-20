import Link from 'next/link';

export default function HomePage() {
  return (
    <main className="min-h-screen bg-stone-50">
      {/* Nav */}
      <nav className="border-b border-stone-200 bg-white sticky top-0 z-50">
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 h-16 flex items-center justify-between">
          <div className="flex items-center gap-2">
            <span className="w-2 h-2 rounded-full bg-green-500 inline-block" />
            <span className="text-lg font-bold tracking-tight">Work Match</span>
            <span className="text-xs text-stone-400 ml-1">ワークマッチ</span>
          </div>
          <div className="flex items-center gap-3">
            <Link href="/jobs" className="text-sm text-stone-600 hover:text-stone-900">
              求人を探す
            </Link>
            <Link href="/auth/login" className="btn-secondary text-sm">
              ログイン
            </Link>
            <Link href="/auth/register" className="btn-primary text-sm">
              無料登録
            </Link>
          </div>
        </div>
      </nav>

      {/* Hero */}
      <section className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-24 text-center">
        <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-green-50 border border-green-200 text-green-700 text-xs font-medium mb-8">
          <span className="w-1.5 h-1.5 rounded-full bg-green-500 inline-block" />
          AI-Powered Recruitment · 日英バイリンガル対応
        </div>
        <h1 className="text-5xl sm:text-6xl font-bold tracking-tight text-stone-900 mb-6 leading-tight">
          日本で理想の
          <br />
          <span className="text-green-700">キャリアを見つけよう</span>
        </h1>
        <p className="text-xl text-stone-500 max-w-2xl mx-auto mb-10">
          AIが履歴書を解析し、あなたのスキルと経験に最適な求人をマッチング。
          JLPT・TOEICスコアも考慮したセマンティック検索で、
          キーワード検索では見つからない機会を発見。
        </p>
        <div className="flex flex-col sm:flex-row items-center justify-center gap-4">
          <Link href="/auth/register?role=seeker" className="btn-primary px-8 py-3 text-base">
            求職者として登録
          </Link>
          <Link href="/auth/register?role=recruiter" className="btn-secondary px-8 py-3 text-base">
            採用担当者として登録
          </Link>
        </div>
      </section>

      {/* Stats */}
      <section className="border-y border-stone-200 bg-white py-12">
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-8 text-center">
            {[
              { value: '10,000+', label: '求人掲載中', labelEn: 'Active Jobs' },
              { value: '50,000+', label: '登録求職者', labelEn: 'Job Seekers' },
              { value: '2,000+', label: '掲載企業', labelEn: 'Companies' },
              { value: '<200ms', label: 'AI マッチング', labelEn: 'AI Match Speed' },
            ].map((stat) => (
              <div key={stat.value}>
                <div className="text-3xl font-bold text-stone-900">{stat.value}</div>
                <div className="text-sm font-medium text-stone-700 mt-1">{stat.label}</div>
                <div className="text-xs text-stone-400">{stat.labelEn}</div>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Features */}
      <section className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-24">
        <h2 className="text-3xl font-bold text-center mb-16">
          なぜ Work Match が選ばれるのか
        </h2>
        <div className="grid sm:grid-cols-3 gap-8">
          {[
            {
              icon: '🤖',
              title: 'AI履歴書解析',
              titleEn: 'AI Resume Parsing',
              desc: 'PDF・DOCXをアップロードするだけで、OCRとNLPが自動的に構造化データに変換。JLPTスコアも自動認識。',
            },
            {
              icon: '🎯',
              title: 'セマンティックマッチング',
              titleEn: 'Semantic Matching',
              desc: 'キーワード一致ではなく意味的な互換性でマッチング。ベクトル検索で業界横断的な機会を発見。',
            },
            {
              icon: '🌐',
              title: '日英バイリンガル',
              titleEn: 'Bilingual Support',
              desc: '日本語と英語を完全サポート。外国籍エンジニアも日本のIT企業に直接アクセス可能。',
            },
          ].map((f) => (
            <div key={f.title} className="card p-6">
              <div className="text-3xl mb-4">{f.icon}</div>
              <h3 className="text-lg font-semibold mb-1">{f.title}</h3>
              <p className="text-xs text-stone-400 mb-3">{f.titleEn}</p>
              <p className="text-sm text-stone-600 leading-relaxed">{f.desc}</p>
            </div>
          ))}
        </div>
      </section>

      {/* Footer */}
      <footer className="border-t border-stone-200 bg-white py-8">
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 flex flex-col sm:flex-row items-center justify-between gap-4 text-sm text-stone-400">
          <span>© 2026 Work Match Inc. All rights reserved.</span>
          <div className="flex gap-6">
            <Link href="/privacy" className="hover:text-stone-700">プライバシーポリシー</Link>
            <Link href="/terms" className="hover:text-stone-700">利用規約</Link>
            <Link href="/contact" className="hover:text-stone-700">お問い合わせ</Link>
          </div>
        </div>
      </footer>
    </main>
  );
}
