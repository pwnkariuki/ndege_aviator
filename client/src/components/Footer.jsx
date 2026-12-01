import { Link } from 'react-router-dom';

export default function Footer() {
  return (
    <footer className="site-footer">
      <div className="footer-inner">
        <div className="footer-col brand-col">
          <div className="footer-logo">ndege</div>
          <p>The home of Aviator in Kenya. Play responsibly.</p>
          <div className="socials">
            <span>f</span><span>X</span><span>in</span><span>▶</span>
          </div>
        </div>
        <div className="footer-col">
          <h4>BETIKA</h4>
          <Link to="/aviator">Play Aviator</Link>
          <Link to="/account">My Account</Link>
        </div>
        <div className="footer-col">
          <h4>HELP</h4>
          <Link to="/account">My Account</Link>
          <Link to="/account?tab=transactions">Transactions</Link>
          <span>Contact Support</span>
          <span>Responsible Gaming</span>
        </div>
        <div className="footer-col">
          <h4>PAYMENTS</h4>
          <div className="payment-badges">
            <span>M-PESA</span><span>AIRTEL</span><span>TKASH</span>
          </div>
          <p className="footer-note">18+. Bet responsibly. This is a demonstration clone for educational purposes.</p>
        </div>
      </div>
      <div className="footer-bottom">
        <span>© {new Date().getFullYear()} Betika clone. Demo project.</span>
        <span>Terms · Privacy · Cookies</span>
      </div>
    </footer>
  );
}
