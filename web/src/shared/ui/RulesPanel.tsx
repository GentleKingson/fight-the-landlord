import { useId, useState } from 'react';

type RulesChapter = 'flow' | 'hands' | 'scoring';

const CHAPTERS: ReadonlyArray<{ id: RulesChapter; title: string; subtitle: string }> = [
  { id: 'flow', title: '01 流程与胜负', subtitle: '叫抢 · 阵营 · 领出' },
  { id: 'hands', title: '02 牌型与大小', subtitle: '常规牌型 · 炸弹王炸' },
  { id: 'scoring', title: '03 倍数与操作', subtitle: '计分 · 榜单 · 快捷键' }
];

/** Chaptered Dou Dizhu rules summary displayed in the lobby panel and table drawer. */
export function RulesPanel() {
  const [chapter, setChapter] = useState<RulesChapter>('flow');
  const idPrefix = useId();
  const activeTabId = `${idPrefix}-tab-${chapter}`;
  const activePanelId = `${idPrefix}-panel-${chapter}`;

  return (
    <div className="rules-panel">
      <div className="rules-rail" role="tablist" aria-label="规则章节">
        {CHAPTERS.map((item) => {
          const isActive = chapter === item.id;
          return (
            <button
              key={item.id}
              id={`${idPrefix}-tab-${item.id}`}
              type="button"
              role="tab"
              aria-selected={isActive}
              aria-controls={`${idPrefix}-panel-${item.id}`}
              className={`rules-nav${isActive ? ' is-active' : ''}`}
              onClick={() => setChapter(item.id)}
            >
              <strong>{item.title}</strong>
              <span>{item.subtitle}</span>
            </button>
          );
        })}
      </div>

      <div
        id={activePanelId}
        className="rules-stage"
        role="tabpanel"
        aria-labelledby={activeTabId}
      >
        {chapter === 'flow' ? (
          <>
            <div className="rules-cards">
              <div className="rules-card">
                <strong>叫抢定地主</strong>
                <p>顺次叫抢，不叫失去本轮抢权；全不叫重发。地主拿 3 张底牌先出。</p>
              </div>
              <div className="rules-card">
                <strong>1 打 2 阵营胜负</strong>
                <p>1 名地主对抗 2 名农民；同阵营任一人先出完手牌，全阵营获胜。</p>
              </div>
              <div className="rules-card">
                <strong>跟牌与新一轮</strong>
                <p>跟牌同型同张数更大；另两家均不出后由最后出牌者领出。</p>
              </div>
            </div>
            <div className="rules-strip">
              领出不能选「不出」；最后 5 秒强化视觉提醒，超时由系统自动处理。
            </div>
          </>
        ) : null}

        {chapter === 'hands' ? (
          <>
            <div className="rules-hands">
              <div className="rules-hand"><strong>单张 / 对子</strong><code>K · 33</code></div>
              <div className="rules-hand"><strong>三张 / 三带一·二</strong><code>3334 · 33344</code></div>
              <div className="rules-hand"><strong>顺子（5张+）</strong><code>34567</code></div>
              <div className="rules-hand"><strong>连对（3对+）</strong><code>334455</code></div>
              <div className="rules-hand"><strong>飞机 / 四带二</strong><code>333444+翅</code></div>
              <div className="rules-hand rules-hand--power"><strong>炸弹 / 王炸（最大）</strong><code>3333 · 小王大王</code></div>
            </div>
            <div className="rules-strip">
              点数顺序：大王 &gt; 小王 &gt; 2 &gt; A &gt; K … 3 · 顺子、连对和飞机主体不含 2 和王。
            </div>
          </>
        ) : null}

        {chapter === 'scoring' ? (
          <>
            <div className="rules-mults">
              <div className="rules-mult"><strong>×1</strong><span>叫地主起倍</span></div>
              <div className="rules-mult"><strong>×2</strong><span>每次抢地主</span></div>
              <div className="rules-mult"><strong>×2</strong><span>炸弹 / 王炸</span></div>
              <div className="rules-mult"><strong>×2</strong><span>春天 / 反春</span></div>
            </div>
            <div className="rules-strip">
              底分 1，农民 ±(1×倍数)、地主两份（三家零和）。全真人正式局计榜（含电脑为练习局），日/周榜按香港时间零点与周一起算；支持点击、拖动及方向键 + 空格选牌。
            </div>
          </>
        ) : null}
      </div>
    </div>
  );
}
