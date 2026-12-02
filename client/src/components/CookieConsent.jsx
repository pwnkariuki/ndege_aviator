import { useEffect, useState } from 'react';

const STORAGE_KEY = 'ndege_cookie_consent';

export default function CookieConsent() {
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    try {
      if (!localStorage.getItem(STORAGE_KEY)) setVisible(true);
    } catch (_) {
      setVisible(true);
    }
  }, []);

  const decide = (value) => {
    try {
      localStorage.setItem(STORAGE_KEY, value);
    } catch (_) {}
    document.cookie = `ndege_cookie_consent=${value}; path=/; max-age=31536000; SameSite=Lax`;
    setVisible(false);
  };

  if (!visible) return null;

  return (
    <div className="cookie-banner" role="dialog" aria-label="Cookie consent">
      <div className="cookie-banner-text">
        <strong>We use cookies</strong>
        <p>
          Essential cookies keep you signed in and make the game work. You can accept
          all cookies or use only essential ones.
        </p>
      </div>
      <div className="cookie-banner-actions">
        <button className="cookie-btn cookie-btn-secondary" onClick={() => decide('essential')}>
          Essential only
        </button>
        <button className="cookie-btn cookie-btn-primary" onClick={() => decide('all')}>
          Accept all
        </button>
      </div>
    </div>
  );
}
