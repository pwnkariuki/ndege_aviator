import { useEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { useApp } from '../context/AppContext';

const NAV = [
  { label: 'AVIATOR', to: '/aviator', highlight: true },
];

export function Logo() {
  return (
    <Link to="/" className="brand" aria-label="Betika home">
      <span className="brand-mark">
        <span className="brand-mark-wing" />
      </span>
      <span className="brand-word">ndege</span>
    </Link>
  );
}

export default function Header() {
  const { user, balance, isAuthenticated, logout } = useApp();
  const [menuOpen, setMenuOpen] = useState(false);
  const [userOpen, setUserOpen] = useState(false);
  const dropdownRef = useRef(null);
  const navigate = useNavigate();
  const location = useLocation();

  useEffect(() => {
    function onClick(event) {
      if (dropdownRef.current && !dropdownRef.current.contains(event.target)) setUserOpen(false);
    }
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, []);

  const onLogout = async () => {
    await logout();
    setUserOpen(false);
    navigate('/');
  };

  return (
    <header className="site-header">
      <div className="header-inner">
        <button className="hamburger" onClick={() => setMenuOpen((v) => !v)} aria-label="Toggle menu">
          <span /><span /><span />
        </button>

        <Logo />

        <nav className={`main-nav ${menuOpen ? 'open' : ''}`}>
          {NAV.map((item) => {
            const isCurrent = item.to === '/'
              ? location.pathname === '/' && !location.search
              : item.to.startsWith('/?')
                ? location.pathname === '/' && location.search === item.to.slice(1)
                : location.pathname === item.to;
            const className = `nav-link ${isCurrent ? 'active' : ''} ${item.highlight ? 'nav-highlight' : ''}`;
            return (
              <Link key={item.label} to={item.to} className={className} onClick={() => setMenuOpen(false)}>
                {item.label}
              </Link>
            );
          })}
        </nav>

        <div className="header-actions">
          {isAuthenticated ? (
            <>
              <Link to="/account" className="balance-chip" title="Account balance">
                <span className="balance-label">BALANCE</span>
                <span className="balance-value">KSh {Number(balance).toLocaleString('en-KE', { minimumFractionDigits: 2 })}</span>
              </Link>
              <Link to="/account" className="btn-deposit">DEPOSIT</Link>
              <div className="user-menu" ref={dropdownRef}>
                <button className="user-trigger" onClick={() => setUserOpen((v) => !v)}>
                  <span className="avatar">{user?.username?.slice(0, 1).toUpperCase()}</span>
                  <span className="user-name">{user?.username}</span>
                  <span className="caret">▾</span>
                </button>
                {userOpen && (
                  <div className="user-dropdown">
                    <div className="dropdown-head">
                      <span className="avatar large">{user?.username?.slice(0, 1).toUpperCase()}</span>
                      <div>
                        <strong>{user?.username}</strong>
                        <small>{user?.email}</small>
                      </div>
                    </div>
                    <Link to="/account" onClick={() => setUserOpen(false)}>My Account</Link>
                    <Link to="/account?tab=transactions" onClick={() => setUserOpen(false)}>Transactions</Link>
                    <Link to="/account?tab=bets" onClick={() => setUserOpen(false)}>My Bets</Link>
                    <button onClick={onLogout}>Log Out</button>
                  </div>
                )}
              </div>
            </>
          ) : (
            <>
              <Link to="/login" className="btn-login">LOG IN</Link>
              <Link to="/register" className="btn-signup">SIGN UP</Link>
            </>
          )}
        </div>
      </div>
    </header>
  );
}
