import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useApp } from '../context/AppContext';
import { api } from '../api';
import { Logo } from '../components/Header';

export default function Register() {
  const { register } = useApp();
  const navigate = useNavigate();
  const [form, setForm] = useState({ name: '', phone: '', password: '', confirm: '' });
  const [otp, setOtp] = useState('');
  const [otpSent, setOtpSent] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [sending, setSending] = useState(false);
  const [agreed, setAgreed] = useState(true);

  const sendCode = async () => {
    setError('');
    if (!form.phone.trim()) {
      setError('Enter a phone number first.');
      return;
    }
    setSending(true);
    try {
      await api.post('/auth/otp/send', { phone: form.phone.trim() });
      setOtpSent(true);
    } catch (err) {
      setError(err.message);
    } finally {
      setSending(false);
    }
  };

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
    if (!otpSent) {
      setError('Please verify your phone number first.');
      return;
    }
    setBusy(true);
    try {
      await register({
        name: form.name.trim(),
        phone: form.phone.trim(),
        password: form.password,
        otp: otp.trim(),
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
              <div style={{ display: 'flex', gap: 8 }}>
                <input
                  type="tel"
                  placeholder="07XXXXXXXX"
                  value={form.phone}
                  onChange={(e) => setForm({ ...form, phone: e.target.value })}
                  required
                  style={{ flex: 1 }}
                />
                <button type="button" className="btn-outline-dark" onClick={sendCode} disabled={sending || otpSent}>
                  {sending ? 'Sending…' : otpSent ? 'Sent' : 'Send code'}
                </button>
              </div>
            </label>
            {otpSent && (
              <label>
                <span>Verification code</span>
                <input
                  type="text"
                  placeholder="6-digit code"
                  value={otp}
                  onChange={(e) => setOtp(e.target.value)}
                  maxLength={6}
                  required
                />
              </label>
            )}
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
