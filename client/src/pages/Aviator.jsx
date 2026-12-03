import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api';
import { emit, on, off } from '../socket';
import { useApp } from '../context/AppContext';

const QUICK = [50, 100, 200, 500, 1000];
const KENYAN_NAMES = ['Wanjiku', 'Otieno', 'Kamau', 'Achieng', 'Mwangi', 'Njeri', 'Odhiambo', 'Wambui', 'Kipchoge', 'Chebet', 'Mutua', 'Atieno', 'Kariuki', 'Nyambura', 'Omondi'];
const MAX_SAMPLES = 340;

function planePosition(sample) {
  if (!sample) return { x: 30, y: 372 };
  // Smooth curve: x grows with time, y rises with multiplier but eases near top
  const tNorm = Math.min(1, (sample.t || 0) / 25000);
  const mClamped = Math.min(sample.m, 26);
  const x = 30 + (1 - Math.pow(1 - tNorm, 2.2)) * 940;
  const y = 372 - (Math.pow(mClamped / 26, 0.72) * 344);
  return { x: Math.min(970, x), y: Math.max(28, y) };
}

function planeRotation(samples, phase) {
  // Compute tangent angle from recent trajectory for natural banking
  if (phase === 'betting') return -8;
  if (phase === 'crashed') return 90;
  if (!samples || samples.length < 2) return -22;
  const last = samples[samples.length - 1];
  const prev = samples[Math.max(0, samples.length - 4)];
  const pLast = planePosition(last);
  const pPrev = planePosition(prev);
  const dx = pLast.x - pPrev.x;
  const dy = pLast.y - pPrev.y;
  if (dx === 0) return -22;
  const angle = Math.atan2(dy, dx) * (180 / Math.PI);
  // Clamp and ease toward horizontal-ish climb
  const target = Math.max(-45, Math.min(-5, angle));
  return target;
}

function planeBank(samples, phase) {
  // Subtle roll based on acceleration of curve
  if (phase !== 'flying') return 0;
  if (!samples || samples.length < 3) return 0;
  const p0 = planePosition(samples[Math.max(0, samples.length - 3)]);
  const p1 = planePosition(samples[Math.max(0, samples.length - 2)]);
  const p2 = planePosition(samples[samples.length - 1]);
  const a1 = Math.atan2(p1.y - p0.y, p1.x - p0.x);
  const a2 = Math.atan2(p2.y - p1.y, p2.x - p1.x);
  const delta = (a2 - a1) * (180 / Math.PI);
  return Math.max(-12, Math.min(12, delta * 2));
}

function ago(ms) {
  const s = Math.max(1, Math.round((Date.now() - ms) / 1000));
  if (s < 60) return `${s}s ago`;
  return `${Math.floor(s / 60)}m ago`;
}

function makeWin(pool) {
  const names = pool && pool.length ? pool : KENYAN_NAMES;
  const name = names[Math.floor(Math.random() * names.length)];
  const bet = [50, 100, 200, 300, 500, 1000][Math.floor(Math.random() * 6)];
  const mult = +(1.2 + Math.random() * 18.8).toFixed(2);
  const payout = Math.round(bet * mult);
  return { id: `${Date.now()}-${Math.random()}`, name, bet, mult, payout, at: Date.now() };
}

export default function Aviator() {
  const { isAuthenticated, user, balance, toast, refreshBalance } = useApp();
  const [phase, setPhase] = useState('waiting');
  const [roundId, setRoundId] = useState('');
  const [multiplier, setMultiplier] = useState(1);
  const [samples, setSamples] = useState([]);
  const [crashAt, setCrashAt] = useState(null);
  const [history, setHistory] = useState([]);
  const [bettingEndsAt, setBettingEndsAt] = useState(0);
  const [countdown, setCountdown] = useState(0);
  const [amount, setAmount] = useState('100');
  const [autoValue, setAutoValue] = useState('2.00');
  const [betTab, setBetTab] = useState('bet');
  const [autoBet, setAutoBet] = useState(false);
  const [autoCashoutEnabled, setAutoCashoutEnabled] = useState(true);
  const [activeBet, setActiveBet] = useState(null);
  const [result, setResult] = useState(null);
  const [feed, setFeed] = useState([]);
  const [leaderboard, setLeaderboard] = useState([]);
  const [namePool, setNamePool] = useState([]);
  const [simWinners, setSimWinners] = useState(() => Array.from({ length: 4 }, () => makeWin()).map((w, i) => ({ ...w, at: Date.now() - (i + 1) * 45000 })));

  const [betting, setBetting] = useState(false);
  const startRef = useRef(0);
  const listRef = useRef(null);

  const loadSideData = useCallback(async () => {
    try {
      const [hist, board, namesRes] = await Promise.all([
        api.get('/game/history'),
        api.get('/game/leaderboard'),
        api.get('/game/names').catch(() => ({ names: [] })),
      ]);
      setHistory(hist.history || []);
      setLeaderboard(board.leaderboard || []);
      setNamePool(namesRes.names || []);
    } catch (err) {
      toast(err.message, 'error');
    }
  }, [toast]);

  useEffect(() => {
    loadSideData();
    emit('game:requeststate');
  }, [loadSideData]);

  useEffect(() => {
    const onState = (s) => {
      setPhase(s.phase);
      setHistory(s.history || []);
      if (s.roundId) setRoundId(s.roundId);
      if (s.phase === 'betting') {
        setBettingEndsAt(s.bettingEndsAt);
        setMultiplier(1);
        setSamples([]);
        setCrashAt(null);
        setResult(null);
        setActiveBet(null);
      }
      if (s.phase === 'flying') {
        startRef.current = Date.now();
        setSamples([{ t: 0, m: 1 }]);
      }
      if (s.phase === 'crashed') {
        setCrashAt(s.crashPoint ?? 1);
      }
    };

    const onBetting = (d) => {
      setPhase('betting');
      setRoundId(d.roundId);
      setBettingEndsAt(d.bettingEndsAt);
      setMultiplier(1);
      setSamples([]);
      setCrashAt(null);
      setResult(null);
      setActiveBet(null);
      setFeed([]);
      if (d.history) setHistory(d.history);
    };

    const onFlying = (d) => {
      setPhase('flying');
      setRoundId(d.roundId);
      startRef.current = d.startedAt || Date.now();
      setSamples([{ t: 0, m: 1 }]);
      setMultiplier(1);
      setResult(null);
      if (d.history) setHistory(d.history);
    };

    const onTick = (d) => {
      if (d.roundId !== roundId && roundId) return;
      setMultiplier(d.multiplier);
      const t = Math.max(0, Date.now() - startRef.current);
      setSamples((prev) => [...prev.slice(-MAX_SAMPLES), { t, m: d.multiplier }]);
    };

    const onCrashed = (d) => {
      setPhase('crashed');
      setCrashAt(d.crashMultiplier);
      setMultiplier(d.crashMultiplier);
      setHistory(d.history || []);
      // Simulated winners capped by this round's crash multiplier (realistic)
      const crash = Number(d.crashMultiplier) || 1;
      if (crash > 1.05) {
        const count = 2 + Math.floor(Math.random() * 6);
        const newWins = Array.from({ length: count }, () => {
          const mult = Math.max(1.01, 1.01 + Math.random() * (crash - 1.01) * 0.92);
          const bet = [50, 100, 200, 300, 500, 1000][Math.floor(Math.random() * 6)];
          const names = namePool.length ? namePool : KENYAN_NAMES;
          const name = names[Math.floor(Math.random() * names.length)];
          return {
            name,
            bet,
            mult: Number(mult.toFixed(2)),
            payout: Math.round(bet * mult),
            at: Date.now(),
            id: `${Date.now()}-${Math.random()}`,
          };
        });
        setSimWinners((prev) => [...newWins, ...prev].slice(0, 12));
      }
      setActiveBet((bet) => {
        if (bet) {
          setResult({ type: 'lost', multiplier: d.crashMultiplier, amount: bet.amount });
        }
        return null;
      });
      loadSideData();
    };

    const onBetAccepted = (d) => {
      setActiveBet({ betId: d.betId, amount: d.amount });
      refreshBalance();
      toast(`Bet placed · KSh ${Number(d.amount).toLocaleString('en-KE')}`, 'success');
    };

    const onCashedOut = (d) => {
      setActiveBet(null);
      setResult({
        type: 'won',
        multiplier: d.multiplier,
        amount: d.payout,
        automatic: d.automatic,
      });
      refreshBalance();
      toast(`Cashed out at ${d.multiplier}x · KSh ${Number(d.payout).toLocaleString('en-KE')}`, 'success');
    };

    const onBetPlaced = (d) => {
      if (d.mine) return;
      setFeed((prev) => [{ ...d, id: `${Date.now()}-${Math.random()}` }, ...prev].slice(0, 6));
    };

    const onAuth = (d) => {
      if (d?.activeBet) setActiveBet(d.activeBet);
    };

    const onError = (msg) => toast(msg, 'error');

    on('game:state', onState);
    on('round:betting', onBetting);
    on('round:flying', onFlying);
    on('round:tick', onTick);
    on('round:crashed', onCrashed);
    on('game:betaccepted', onBetAccepted);
    on('game:cashedout', onCashedOut);
    on('round:betplaced', onBetPlaced);
    on('game:authenticated', onAuth);
    on('game:error', onError);

    return () => {
      off('game:state', onState);
      off('round:betting', onBetting);
      off('round:flying', onFlying);
      off('round:tick', onTick);
      off('round:crashed', onCrashed);
      off('game:betaccepted', onBetAccepted);
      off('game:cashedout', onCashedOut);
      off('round:betplaced', onBetPlaced);
      off('game:authenticated', onAuth);
      off('game:error', onError);
    };
  }, [roundId, loadSideData, refreshBalance, toast, namePool]);

  useEffect(() => {
    if (phase !== 'betting' || !bettingEndsAt) return undefined;
    const id = setInterval(() => {
      setCountdown(Math.max(0, (bettingEndsAt - Date.now()) / 1000));
    }, 100);
    return () => clearInterval(id);
  }, [phase, bettingEndsAt]);

  useEffect(() => {
    const id = setInterval(() => setSimWinners((w) => [...w]), 1000);
    return () => clearInterval(id);
  }, []);

  useEffect(() => {
    if (listRef.current) listRef.current.scrollTop = listRef.current.scrollHeight;
  }, [history.length]);

  useEffect(() => {
    if (phase !== 'betting' || !autoBet || !isAuthenticated || activeBet) return;
    const t = setTimeout(() => { placeBet(); }, 250);
    return () => clearTimeout(t);
  }, [phase, autoBet, isAuthenticated, activeBet]);

  const placeBet = async () => {
    if (!isAuthenticated) {
      try {
        await api.get('/auth/me');
      } catch (_) {
        return toast('Log in to place a bet.', 'error');
      }
    }
    const value = Number(amount);
    if (!value || value < 10) return toast('Minimum bet is KSh 10.', 'error');
    if (value > balance) return toast('Insufficient balance.', 'error');
    const auto = autoCashoutEnabled && autoValue ? Number(autoValue) : null;
    if (auto !== null && (auto < 1.1 || auto > 30)) {
      return toast('Auto cash-out must be between 1.10x and 30x.', 'error');
    }
    setBetting(true);
    try {
      const res = await api.post('/game/bet', {
        amount: value,
        autoCashout: auto,
      });
      refreshBalance();
      if (res?.queued) toast('Bet queued for the next round.', 'info');
    } catch (err) {
      toast(err.message, 'error');
    } finally {
      setBetting(false);
    }
  };

  const cashOut = () => {
    if (!activeBet) return;
    emit('game:cashout', activeBet.betId);
  };

  const points = useMemo(
    () => samples.map((s, i) => `${planePosition(s).x},${planePosition(s).y}`).join(' '),
    [samples]
  );
  const plane = planePosition(samples[samples.length - 1]);
  const rotation = planeRotation(samples, phase);
  const bank = planeBank(samples, phase);
  const potential = activeBet ? activeBet.amount * multiplier : 0;

  return (
    <main className="aviator-page">
      <div className="aviator-shell">
        <div className="aviator-main">
          <div className={`game-card phase-${phase}`}>
            <div className="game-card-head">
              <div className="game-title">
                <span className="game-icon">✈️</span>
                <div>
                  <h1>AVIATOR</h1>
                  <small>Ndege Crash Game</small>
                </div>
              </div>
              <div className="round-info">
                <span className={`phase-pill ${phase}`}>{phaseLabel(phase)}</span>
                <span className="round-id">#{roundId?.slice(-6) || '—'}</span>
              </div>
            </div>

            <div className="round-history-bar">
              {history.slice(0, 12).map((h) => (
                <span key={h.id} className={`history-chip ${Number(h.multiplier || h.crash_multiplier) >= 2 ? 'hot' : ''}`} title={h.endedAt ? new Date(h.endedAt).toLocaleString() : h.id}>
                  {Number(h.multiplier || h.crash_multiplier).toFixed(2)}x
                </span>
              ))}
              {!history.length && <span className="muted">No rounds yet</span>}
            </div>

            <div className="flight-area">
              <div className="sky-grid" />
              <div className="sky-cloud c1" /><div className="sky-cloud c2" /><div className="sky-cloud c3" />
              <svg className="flight-svg" viewBox="0 0 1000 400" preserveAspectRatio="none">
                <defs>
                  <linearGradient id="trailGrad" x1="0" y1="1" x2="1" y2="0">
                    <stop offset="0%" stopColor="#4ade80" />
                    <stop offset="60%" stopColor="#fed800" />
                    <stop offset="100%" stopColor="#ff6b35" />
                  </linearGradient>
                </defs>
                {points && <polyline points={points} fill="none" stroke="url(#trailGrad)" strokeWidth="5" strokeLinejoin="round" strokeLinecap="round" />}
                {crashAt && phase === 'crashed' && (
                  <>
                    <circle cx={plane.x} cy={plane.y} r="7" fill="#ff4444" />
                    <text x={plane.x + 14} y={plane.y - 8} fill="#ff6b6b" fontSize="20" fontWeight="800">{crashAt}x</text>
                  </>
                )}
              </svg>
              {phase !== 'betting' && (
                <div className="plane-wrap" style={{ left: `${(plane.x / 1000) * 100}%`, top: `${(plane.y / 400) * 100}%`, transform: `rotate(${rotation}deg) translate(-50%, -50%) rotate(${bank}deg)` }}>
                  <span>✈️</span>
                  {phase === 'flying' && <div className="flight-trail" />}
                </div>
              )}
              {phase === 'betting' && (
                <div className="plane-idle" style={{ transform: `rotate(${bank}deg)` }}>✈️</div>
              )}

              <div className="multiplier-display">
                <span className={`multiplier-value ${phase}`}>{multiplier.toFixed(2)}<small>x</small></span>
                {phase === 'betting' && <span className="next-round">NEXT ROUND IN <b>{countdown.toFixed(1)}s</b></span>}
                {phase === 'crashed' && <span className="crashed-label">CRASHED AT {crashAt}x</span>}
              </div>

              {result && phase !== 'flying' && (
                <div className={`result-toast ${result.type}`}>
                  {result.type === 'won' ? (
                    <>CASHED OUT AT {result.multiplier}x · <b>+KSh {Number(result.amount).toLocaleString('en-KE')}</b>{result.automatic ? ' (AUTO)' : ''}</>
                  ) : (
                    <>PLANE CRASHED AT {result.multiplier}x · BET LOST</>
                  )}
                </div>
              )}
            </div>

            <div className="game-controls">
              {activeBet && phase === 'flying' && (
                <button className="btn-cashout" onClick={cashOut}>
                  CASH OUT KSh {Number(potential).toLocaleString('en-KE')} <span>{multiplier.toFixed(2)}x</span>
                </button>
              )}

              {activeBet && phase !== 'flying' && (
                <div className="bet-panel">
                  <div className="bet-ready">
                    <span className="ready-check">✓</span>
                    <div><strong>Bet placed</strong><small>KSh {Number(activeBet.amount).toLocaleString('en-KE')} · {phase === 'betting' ? 'waits for take-off' : 'queued for next round'}</small></div>
                  </div>
                </div>
              )}

              {(!activeBet || phase === 'flying' || phase === 'crashed') && (
                <div className="bet-panel betika-style">
                  <div className="bet-tabs">
                    <button className={betTab === 'bet' ? 'active' : ''} onClick={() => setBetTab('bet')}>Bet</button>
                    <button className={betTab === 'auto' ? 'active' : ''} onClick={() => setBetTab('auto')}>Auto</button>
                  </div>
                  <div className="amount-box">
                    <label>BET AMOUNT (KSh)</label>
                    <div className="amount-input-row">
                      <button className="amount-step" onClick={() => setAmount((v) => String(Math.max(10, Number(v || 0) - 10)))}>−</button>
                      <input type="number" min="10" value={amount} onChange={(e) => setAmount(e.target.value)} />
                      <button className="amount-step" onClick={() => setAmount((v) => String(Number(v || 0) + 10))}>+</button>
                    </div>
                    <div className="quick-chips">{[100, 250, 1000, 5000].map((q) => <button key={q} onClick={() => setAmount(String(q))}>{q.toLocaleString('en-KE')}</button>)}</div>
                  </div>
                  <div className="bet-toggles">
                    <div className="toggle-row">
                      <span>Auto bet</span>
                      <button className={`toggle ${autoBet ? 'on' : ''}`} onClick={() => setAutoBet((v) => !v)} aria-pressed={autoBet} />
                    </div>
                    <div className="toggle-row">
                      <span>Auto Cash Out</span>
                      <button className={`toggle ${autoCashoutEnabled ? 'on' : ''}`} onClick={() => setAutoCashoutEnabled((v) => !v)} aria-pressed={autoCashoutEnabled} />
                      {autoCashoutEnabled && (
                        <div className="auto-input">
                          <input type="number" min="1.1" max="30" step="0.1" value={autoValue} placeholder="1.10" onChange={(e) => setAutoValue(e.target.value)} />
                          <span>x</span>
                        </div>
                      )}
                    </div>
                  </div>
                  {phase !== 'betting' && <div className="bet-note">Bet will be placed for the next round.</div>}
                  <button className="btn-bet" onClick={placeBet} disabled={betting || !isAuthenticated}>
                    {betting ? 'PLACING…' : isAuthenticated ? `BET KSh ${Number(amount || 0).toLocaleString('en-KE')}` : 'LOG IN TO BET'}
                  </button>
                </div>
              )}

              {phase === 'crashed' && !activeBet && (
                <div className="waiting-panel">
                  <span>Next round starts shortly…</span>
                  <div className="waiting-bar"><div /></div>
                </div>
              )}
            </div>
          </div>


        </div>

        <aside className="aviator-side">
          <div className="side-card how-to">
            <h3>HOW TO PLAY</h3>
            <ol>
              <li><span>1</span><p>Place your bet before the plane takes off.</p></li>
              <li><span>2</span><p>The multiplier rises as the plane flies.</p></li>
              <li><span>3</span><p>Cash out before the plane crashes to win.</p></li>
            </ol>
            <div className="tip">Set <b>auto cash-out</b> to lock in your win automatically at your target multiplier.</div>
          </div>

          <div className="side-card winners-card">
            <div className="below-head winners-head">
              <h3><span className="winners-icon">🏆</span> RECENT WINNERS</h3>
              <span className="live-pill"><span className="lw-dot" />Live</span>
            </div>
            <div className="lw-list">
              {simWinners.length === 0 && (
                <div className="winners-empty">
                  <span>✈️</span>
                  <p>No winners yet — be the first to cash out!</p>
                </div>
              )}
              {simWinners.map((w, i) => {
                const mult = Number(w.mult ?? w.multiplier ?? 1);
                return (
                  <div key={w.id || i} className={`lw-row ${i === 0 ? 'lw-new' : ''} ${mult >= 5 ? 'big-win' : ''}`}>
                    <span className="lw-rank">{i < 3 ? ['🥇', '🥈', '🥉'][i] : `#${i + 1}`}</span>
                    <span className="lw-avatar">{String(w.name || '?').charAt(0).toUpperCase()}</span>
                    <div className="lw-info">
                      <b>{w.name}</b>
                      <small>
                        <span className="lw-mult">{mult.toFixed(2)}x</span>
                        <span className="lw-bet"> · KSh {Number(w.bet || 0).toLocaleString('en-KE')}</span>
                      </small>
                    </div>
                    <div className="lw-amt">
                      <strong>KSh {Number(w.payout).toLocaleString('en-KE', { maximumFractionDigits: 0 })}</strong>
                      <small className="lw-time">{ago(w.at || Date.now())}</small>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </aside>
      </div>
    </main>
  );
}

function phaseLabel(phase) {
  return { betting: 'BETTING', flying: 'FLYING', crashed: 'CRASHED', waiting: 'WAITING' }[phase] || phase.toUpperCase();
}
