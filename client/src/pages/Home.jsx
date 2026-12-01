import { Link } from 'react-router-dom';
import { useApp } from '../context/AppContext';

export default function Home() {
  const { isAuthenticated } = useApp();

  return (
    <main className="aviator-page">
      <div style={{ maxWidth: 900, margin: '60px auto', textAlign: 'center' }}>
        <div style={{ fontSize: 80, marginBottom: 16 }}>✈️</div>
        <h1 style={{ color: '#fff', fontSize: 48, marginBottom: 8 }}>AVIATOR</h1>
        <p style={{ color: '#b6c2cd', fontSize: 16, marginBottom: 32, maxWidth: 500, margin: '0 auto 32px' }}>
          Watch the plane take off. Watch the multiplier grow. Cash out before it flies away.
        </p>
        <Link to="/aviator" className="btn-yellow" style={{ fontSize: 18, padding: '14px 40px' }}>
          PLAY AVIATOR ✈️
        </Link>
        {!isAuthenticated && (
          <div style={{ marginTop: 32 }}>
            <Link to="/register" className="link-green">Create an account</Link>
            <span style={{ color: '#b6c2cd', margin: '0 12px' }}>·</span>
            <Link to="/login" className="link-green">Log in</Link>
          </div>
        )}
      </div>
    </main>
  );
}
