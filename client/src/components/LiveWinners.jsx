import { useEffect, useState } from 'react';

const NAMES = [
  'Wanjiku M.', 'Otieno K.', 'Kamau J.', 'Akinyi A.', 'Mwangi P.',
  'Chebet R.', 'Ochieng D.', 'Njeri W.', 'Kiptoo S.', 'Auma L.',
  'Mutua B.', 'Wambui C.', 'Kariuki T.', 'Atieno E.', 'Koech V.',
  'Nyambura G.', 'Odhiambo F.', 'Cherono H.', 'Kimani N.', 'Achieng Z.',
];

const BETS = [50, 100, 200, 300, 500, 1000, 2000, 5000];

function makeWin() {
  const name = NAMES[Math.floor(Math.random() * NAMES.length)];
  const bet = BETS[Math.floor(Math.random() * BETS.length)];
  const mult = +(1.2 + Math.random() * 18.8).toFixed(2);
  const payout = Math.round(bet * mult);
  return { id: `${Date.now()}-${Math.random()}`, name, bet, mult, payout, at: Date.now() };
}

function ago(ms) {
  const s = Math.max(1, Math.round((Date.now() - ms) / 1000));
  if (s < 60) return `${s}s ago`;
  return `${Math.floor(s / 60)}m ago`;
}

export default function LiveWinners() {
  const [wins, setWins] = useState(() => Array.from({ length: 4 }, makeWin).map((w, i) => ({ ...w, at: Date.now() - (i + 1) * 45000 })));

  useEffect(() => {
    const id = setInterval(() => {
      setWins((prev) => [makeWin(), ...prev].slice(0, 6));
    }, 3200);
    const tick = setInterval(() => setWins((w) => [...w]), 1000);
    return () => { clearInterval(id); clearInterval(tick); };
  }, []);

  return (
    <div className="live-winners-popup">
      <div className="lw-head">
        <span className="lw-dot" />
        <h4>LIVE WINNERS</h4>
        <span className="lw-sub">past minutes</span>
      </div>
      <div className="lw-list">
        {wins.map((w, i) => (
          <div key={w.id} className={`lw-row ${i === 0 ? 'lw-new' : ''}`}>
            <span className="lw-avatar">{w.name.charAt(0)}</span>
            <div className="lw-info">
              <b>{w.name}</b>
              <small>won at {w.mult}x</small>
            </div>
            <div className="lw-amt">
              <strong>KSh {w.payout.toLocaleString('en-KE')}</strong>
              <small>{ago(w.at)}</small>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}