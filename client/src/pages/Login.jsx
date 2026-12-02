import { useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { useApp } from '../context/AppContext';
import { Logo } from '../components/Header';

export default function Login() {
  const { login } = useApp();
  const navigate = useNavigate();
  const location = useLocation();
  const [form, setForm] = useState({ identifier: '', password: '' });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const from = location.state?.from?.pathname || '/';

  const submit = async (e) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await login(form.identifier.trim(), form.password);
      navigate(from, { replace: true });
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="auth-page">
      <div className="auth-panel">
        <div className="auth-card">
          <div className="auth-card-head">
            <Logo />
            <h1>Welcome back</h1>
            <p>Log in to start playing Aviator.</p>
          </div>

          {error && <div className="form-error">{error}</div>}

          <form onSubmit={submit} className="auth-form">
            <label>
              <span>Phone number or name</span>
              <input
                type="text"
                autoComplete="username"
                placeholder="07XXXXXXXX or your name"
                value={form.identifier}
                onChange={(e) => setForm({ ...form, identifier: e.target.value })}
                required
              />
            </label>
            <label>
              <span>Password</span>
              <input
                type="password"
                autoComplete="current-password"
                placeholder="Your password"
                value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
                required
              />
            </label>
            <div className="form-row-between">
              <label className="checkbox"><input type="checkbox" defaultChecked /> <span>Remember me</span></label>
              <Link to="/register" className="link-green">Forgot password?</Link>
            </div>
            <button className="btn-primary full" disabled={busy}>
              {busy ? <span className="btn-spinner" /> : 'LOG IN'}
            </button>
          </form>

          <div className="auth-divider"><span>or</span></div>
          <p className="auth-switch">Don't have an account? <Link to="/register">Sign up now</Link></p>
          <div className="demo-hint">
            <strong>Demo tip:</strong> create an account and get KSh 500 free credit to play Aviator instantly.
          </div>
        </div>

        <div className="auth-aside">
          <div className="aside-glow" />
          <h2>Your game.<br />Your rules.</h2>
          <p>Log in and watch the plane take off.</p>
          <div className="aside-features">
            <div><span>✈️</span><p><strong>Aviator</strong><br />Cash out before the plane flies</p></div>
          </div>
        </div>
      </div>
    </main>
  );
}
