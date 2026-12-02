import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useApp } from '../context/AppContext';
import { Logo } from '../components/Header';

export default function Register() {
  const { register } = useApp();
  const navigate = useNavigate();
  const [form, setForm] = useState({ name: '', phone: '', password: '', confirm: '' });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [agreed, setAgreed] = useState(true);

  const submit = async (e) => {
    e.preventDefault();
    setError('');
    if (form.password !== form.confirm) {
      setError('Passwords do not match.');
      return;
    }
    if (!agreed) {
      setError('Please accept the terms and conditions.');
      return;
    }
    setBusy(true);
    try {
      await register({
        name: form.name.trim(),
        phone: form.phone.trim(),
        password: form.password,
      });
      navigate('/', { replace: true });
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="auth-page">
      <div className="auth-panel register-panel">
        <div className="auth-card">
          <div className="auth-card-head">
            <Logo />
            <h1>Create your account</h1>
            <p>Join and get KSh 500 welcome bonus to play Aviator.</p>
          </div>

          {error && <div className="form-error">{error}</div>}

          <form onSubmit={submit} className="auth-form">
            <label>
              <span>Name</span>
              <input
                type="text"
                placeholder="Your name"
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                minLength={2}
                required
              />
            </label>
            <label>
              <span>Phone number</span>
              <input
                type="tel"
                placeholder="07XXXXXXXX"
                value={form.phone}
                onChange={(e) => setForm({ ...form, phone: e.target.value })}
                required
              />
            </label>
            <div className="form-grid-2">
              <label>
                <span>Password</span>
                <input
                  type="password"
                  placeholder="8+ characters"
                  value={form.password}
                  onChange={(e) => setForm({ ...form, password: e.target.value })}
                  minLength={8}
                  required
                />
              </label>
              <label>
                <span>Confirm password</span>
                <input
                  type="password"
                  placeholder="Repeat password"
                  value={form.confirm}
                  onChange={(e) => setForm({ ...form, confirm: e.target.value })}
                  minLength={8}
                  required
                />
              </label>
            </div>
            <label className="checkbox terms">
              <input type="checkbox" checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />
              <span>I agree to the <b>Terms & Conditions</b> and confirm I am 18 or older.</span>
            </label>
            <button className="btn-primary full" disabled={busy}>
              {busy ? <span className="btn-spinner" /> : 'CREATE ACCOUNT'}
            </button>
          </form>

          <div className="auth-divider"><span>already registered?</span></div>
          <p className="auth-switch">Have an account? <Link to="/login">Log in</Link></p>
        </div>

        <div className="auth-aside register-aside">
          <div className="aside-glow" />
          <h2>Join the action today.</h2>
          <p>Register in seconds and start playing Aviator now.</p>
          <div className="bonus-card">
            <span className="bonus-tag">WELCOME BONUS</span>
            <strong>KSh 500</strong>
            <small>Play Aviator instantly</small>
          </div>
        </div>
      </div>
    </main>
  );
}
