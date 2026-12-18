import { useRef, useState } from 'react';

interface Stats {
  total: number;
  recent: number;
  wins: number;
  landlord_games: number;
  landlord_wins: number;
}

function rate(wins: number, games: number) {
  return games ? Math.round((wins * 100) / games) + '%' : '—';
}

export function CasualDetails() {
  const dialog = useRef<HTMLDialogElement>(null);
  const [stats, setStats] = useState<Stats | 'error' | null>(null);

  async function open() {
    setStats(null);
    dialog.current?.showModal();
    try {
      const response = await fetch('/api/casual', { cache: 'no-store' });
      if (!response.ok) throw new Error();
      setStats(await response.json());
    } catch {
      setStats('error');
    }
  }

  return (
    <>
      <button className="casual-details" aria-label="休闲模式战绩详情" onClick={open}>
        详情
      </button>
      <dialog className="casual-dialog" ref={dialog} aria-labelledby="casual-title">
        <h2 id="casual-title">休闲模式</h2>
        <p>根据你的近期表现自动匹配难度，轻松享受每一局。公平随机发牌，难度仅在对局结束后调整。</p>
        <section aria-live="polite">
          {!stats ? (
            '正在读取战绩…'
          ) : stats === 'error' ? (
            '暂时无法读取战绩，请稍后重试'
          ) : !stats.recent ? (
            '完成第一局后，这里会显示你的胜率。'
          ) : (
            <>
              <strong>{rate(stats.wins, stats.recent)}</strong>
              <div>
                最近 {stats.recent} 局 · {stats.wins} 胜 {stats.recent - stats.wins} 负
              </div>
              <div>
                地主 {rate(stats.landlord_wins, stats.landlord_games)}　农民{' '}
                {rate(stats.wins - stats.landlord_wins, stats.recent - stats.landlord_games)}
              </div>
              <div>累计有效对局 {stats.total} 局</div>
            </>
          )}
        </section>
        <p>胜率按最近 20 局计算。中途退出或托管超过一半的对局不计入统计。</p>
        <form method="dialog">
          <button>关闭</button>
        </form>
      </dialog>
    </>
  );
}
