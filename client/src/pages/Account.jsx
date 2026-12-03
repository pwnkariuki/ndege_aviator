import { useCallback, useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { api } from '../api';
import { useApp } from '../context/AppContext';

const PRESETS = [100, 500, 1000, 2000, 5000];

const fmt = (n) => Number(n).toLocaleString('en-KE', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

export default function Account() {
  const { user, balance, refreshBalance, toast, logout } = useApp();
  const [params, setParams] = useSearchParams();
  const tab = params.get('tab') || 'overview';
  const [transactions, setTransactions] = useState([]);
  const [bets, setBets] = useState([]);
  const [stats, setStats] = useState(null);
  const [amount, setAmount] = useState('1000');
  const [phone, setPhone] = useState('');
  const [busy, setBusy] = useState(false);
  const [mpesaStatus, setMpesaStatus] = useState('');

  const loadTabData = useCallback(async () => {
    try {
      if (tab === 'transactions') {
        const data = await api.get('/account/transactions?limit=50');
        setTransactions(data.transactions || []);
      } else if (tab === 'bets') {
        const [b, s] = await Promise.all([api.get('/account/bets?limit=50'), api.get('/account/stats')]);
        setBets(b.bets || []);
        setStats(s);
      } else if (tab === 'overview') {
        const s = await api.get('/account/stats');
        setStats(s);
      }
    } catch (err) {
      toast(err.message, 'error');
    }
  }, [tab, toast]);

  useEffect(() => { loadTabData(); }, [loadTabData]);

  const setTab = (value) => setParams(value === 'overview' ? {} : { tab: value });

  const moveMoney = async (type) => {
    const value = Number(amount);
    if (!value || value <= 0) return toast('Enter a valid amount.', 'error');
    if (type === 'withdraw' && value > balance) return toast('Insufficient balance.', 'error');
    setBusy(true);
    try {
      if (type === 'deposit') {
        const data = await api.post('/payments/mpesa/stkpush', { amount: value, phone: phone || user?.phone });
        setMpesaStatus('pending');
        toast(data.message || 'STK push sent. Check your phone.', 'info');
        // Poll for completion
        const checkoutId = data.checkoutRequestId;
        let done = false;
        for (let i = 0; i < 20 && !done; i++) {
          await new Promise((r) => setTimeout(r, 3000));
          const s = await api.get(`/payments/mpesa/status/${checkoutId}`);
          if (s.status === 'completed') {
            setMpesaStatus('completed');
            await refreshBalance();
            toast(`Deposit successful · KSh ${Number(s.amount).toLocaleString('en-KE')}`, 'success');
            setAmount('1000');
            loadTabData();
            done = true;
          } else if (s.status === 'failed' || s.status === 'cancelled') {
            setMpesaStatus(s.status);
            toast('Payment was not completed.', 'error');
            done = true;
          }
        }
        if (!done) toast('Payment still pending. Check again later.', 'info');
      } else {
        const data = await api.post('/payments/mpesa/b2c', { amount: value, phone: phone || user?.phone });
        await refreshBalance();
        toast(data.message || 'Withdrawal initiated.', 'success');
        setAmount('1000');
        loadTabData();
      }
    } catch (err) {
      toast(err.message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="account-page">
      <div className="account-container">
        <aside className="account-sidebar">
          <div className="account-identity">
            <span className="avatar xl">{user?.username?.slice(0, 1).toUpperCase()}</span>
            <div><strong>{user?.username}</strong><small>{user?.email}</small></div>
          </div>
          <div className="sidebar-balance">
            <span>AVAILABLE BALANCE</span>
            <strong>KSh {fmt(balance)}</strong>
          </div>
          <nav className="account-nav">
            {[
              ['overview', '🏠', 'Overview'],
              ['wallet', '💳', 'Deposit / Withdraw'],
              ['transactions', '🔄', 'Transactions'],
              ['bets', '🎯', 'My Bets'],
              ['settings', '⚙️', 'Settings'],
            ].map(([key, icon, label]) => (
              <button key={key} className={tab === key ? 'active' : ''} onClick={() => setTab(key)}>
                <span>{icon}</span>{label}
              </button>
            ))}
          </nav>
          <button className="logout-link" onClick={logout}>Log out</button>
        </aside>

        <section className="account-content">
          {tab === 'overview' && (
            <>
              <div className="page-title"><h1>My Account</h1><p>Overview of your betting activity</p></div>
              <div className="overview-cards">
                <div className="overview-balance">
                  <span>WALLET BALANCE</span>
                  <strong>KSh {fmt(balance)}</strong>
                  <div className="balance-actions">
                    <button className="btn-yellow" onClick={() => setTab('wallet')}>DEPOSIT</button>
                    <button className="btn-outline-dark" onClick={() => setTab('wallet')}>WITHDRAW</button>
                  </div>
                </div>
                <div className="stat-card"><span>Total bets</span><strong>{stats?.totalBets ?? 0}</strong><small>All time</small></div>
                <div className="stat-card"><span>Wins</span><strong className="green">{stats?.wins ?? 0}</strong><small>{stats?.winRate ?? 0}% win rate</small></div>
              </div>
              <div className="overview-cards two">
                <div className="stat-card"><span>Total wagered</span><strong>KSh {fmt(stats?.totalWagered || 0)}</strong></div>
                <div className="stat-card"><span>Total won</span><strong className="green">KSh {fmt(stats?.totalWon || 0)}</strong></div>
              </div>
              <div className="quick-play">
                <div><h3>Ready to play Aviator?</h3><p>Place your bet and cash out before the plane crashes.</p></div>
                <Link to="/aviator" className="btn-primary">PLAY NOW ✈️</Link>
              </div>
            </>
          )}

          {tab === 'wallet' && (
            <>
              <div className="page-title"><h1>Deposit & Withdraw</h1><p>Instant simulated M-Pesa transactions</p></div>
              <div className="wallet-grid">
                <div className="wallet-card">
                  <div className="wallet-card-head deposit"><span>↓</span><h3>DEPOSIT (M-PESA)</h3></div>
                  <p>Pay via M-Pesa STK push. Enter amount and phone number.</p>
                  <label>Phone (M-Pesa)<input type="tel" value={phone} placeholder={user?.phone || '07XXXXXXXX'} onChange={(e) => setPhone(e.target.value)} /></label>
                  <label>Amount (KSh)<input type="number" min="1" value={amount} onChange={(e) => setAmount(e.target.value)} /></label>
                  <div className="presets">{PRESETS.map((p) => <button key={p} onClick={() => setAmount(String(p))}>{p}</button>)}</div>
                  <button className="btn-deposit-full" disabled={busy} onClick={() => moveMoney('deposit')}>
                    {busy ? 'Processing…' : 'PAY WITH M-PESA'}
                  </button>
                  {mpesaStatus && <small className="muted">Status: {mpesaStatus}</small>}
                </div>
                <div className="wallet-card">
                  <div className="wallet-card-head withdraw"><span>↑</span><h3>WITHDRAW</h3></div>
                  <p>Send money from your wallet to M-Pesa.</p>
                  <label>Amount (KSh)<input type="number" min="1" value={amount} onChange={(e) => setAmount(e.target.value)} /></label>
                  <div className="presets"><button onClick={() => setAmount(String(balance))}>ALL</button>{PRESETS.map((p) => <button key={p} onClick={() => setAmount(String(p))}>{p}</button>)}</div>
                  <button className="btn-withdraw-full" disabled={busy} onClick={() => moveMoney('withdraw')}>
                    {busy ? 'Processing…' : 'WITHDRAW NOW'}
                  </button>
                </div>
              </div>
              <div className="wallet-info">
                <strong>Payments</strong> — deposits use M-Pesa STK push. Withdrawals are processed to your M-Pesa number (demo in sandbox).
              </div>
            </>
          )}

          {tab === 'transactions' && (
            <>
              <div className="page-title"><h1>Transactions</h1><p>Your complete wallet history</p></div>
              <DataTable
                columns={['Date', 'Type', 'Description', 'Amount', 'Balance', 'Reference']}
                rows={transactions.map((t) => [
                  new Date(t.created_at).toLocaleString('en-KE'),
                  <span key="type" className={`type-badge ${t.type}`}>{t.type}</span>,
                  t.description || '—',
                  <span key="amt" className={['deposit', 'win', 'bonus', 'refund'].includes(t.type) ? 'green' : 'red'}>
                    {['deposit', 'win', 'bonus', 'refund'].includes(t.type) ? '+' : '-'}KSh {fmt(t.amount)}
                  </span>,
                  `KSh ${fmt(t.balance_after)}`,
                  <span key="ref" className="mono small">{t.reference}</span>,
                ])}
                empty="No transactions yet. Make a deposit to get started."
              />
            </>
          )}

          {tab === 'bets' && (
            <>
              <div className="page-title"><h1>My Bets</h1><p>Your Aviator betting history</p></div>
              <DataTable
                columns={['Placed', 'Round', 'Bet', 'Auto cash-out', 'Cashed at', 'Status', 'Payout']}
                rows={bets.map((b) => [
                  new Date(b.placed_at).toLocaleString('en-KE'),
                  <span key="r" className="mono small">{b.round_id}</span>,
                  `KSh ${fmt(b.amount)}`,
                  b.auto_cashout ? `${b.auto_cashout}x` : '—',
                  b.cashout_multiplier ? `${b.cashout_multiplier}x` : b.crash_multiplier ? `${b.crash_multiplier}x` : '—',
                  <span key="s" className={`status-badge ${b.status}`}>{b.status.replace('_', ' ')}</span>,
                  b.cashout_multiplier ? <b key="p" className="green">KSh {fmt(b.amount * b.cashout_multiplier)}</b> : <span key="p" className="red">-KSh {fmt(b.amount)}</span>,
                ])}
                empty="No bets yet. Head to Aviator and place your first bet."
              />
            </>
          )}

          {tab === 'settings' && <Settings />}
        </section>
      </div>
    </main>
  );
}

function DataTable({ columns, rows, empty }) {
  if (!rows.length) return <div className="empty-state">{empty}</div>;
  return (
    <div className="table-wrap">
      <table className="data-table">
        <thead><tr>{columns.map((c) => <th key={c}>{c}</th>)}</tr></thead>
        <tbody>{rows.map((row, i) => <tr key={i}>{row.map((cell, j) => <td key={j}>{cell}</td>)}</tr>)}</tbody>
      </table>
    </div>
  );
}

function Settings() {
  const { user, toast, refreshBalance } = useApp();
  const [profile, setProfile] = useState({ username: user?.username || '', phone: user?.phone || '' });
  const [passwords, setPasswords] = useState({ currentPassword: '', newPassword: '' });
  const [busy, setBusy] = useState(false);

  const saveProfile = async (e) => {
    e.preventDefault();
    setBusy(true);
    try {
      await api.put('/account/profile', profile);
      await refreshBalance();
      toast('Profile updated.', 'success');
    } catch (err) {
      toast(err.message, 'error');
    } finally { setBusy(false); }
  };

  const savePassword = async (e) => {
    e.preventDefault();
    setBusy(true);
    try {
      await api.post('/account/change-password', passwords);
      setPasswords({ currentPassword: '', newPassword: '' });
      toast('Password changed successfully.', 'success');
    } catch (err) {
      toast(err.message, 'error');
    } finally { setBusy(false); }
  };

  return (
    <>
      <div className="page-title"><h1>Settings</h1><p>Manage your profile and security</p></div>
      <div className="settings-grid">
        <form className="settings-card" onSubmit={saveProfile}>
          <h3>Personal details</h3>
          <label>Username<input value={profile.username} onChange={(e) => setProfile({ ...profile, username: e.target.value })} /></label>
          <label>Email<input value={user?.email || ''} disabled /></label>
          <label>Phone<input value={profile.phone} placeholder="07XXXXXXXX" onChange={(e) => setProfile({ ...profile, phone: e.target.value })} /></label>
          <button className="btn-primary" disabled={busy}>SAVE CHANGES</button>
        </form>
        <form className="settings-card" onSubmit={savePassword}>
          <h3>Change password</h3>
          <label>Current password<input type="password" value={passwords.currentPassword} onChange={(e) => setPasswords({ ...passwords, currentPassword: e.target.value })} required /></label>
          <label>New password<input type="password" minLength={8} value={passwords.newPassword} onChange={(e) => setPasswords({ ...passwords, newPassword: e.target.value })} required /></label>
          <small>Must be at least 8 characters with a letter and a number.</small>
          <button className="btn-primary" disabled={busy}>UPDATE PASSWORD</button>
        </form>
      </div>
    </>
  );
}
