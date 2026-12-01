import { useApp } from '../context/AppContext';

export default function Toasts() {
  const { toasts, dismissToast } = useApp();
  return (
    <div className="toast-stack">
      {toasts.map((t) => (
        <div key={t.id} className={`toast toast-${t.type}`} onClick={() => dismissToast(t.id)}>
          <span className="toast-icon">
            {t.type === 'success' ? '✓' : t.type === 'error' ? '!' : 'i'}
          </span>
          <span>{t.message}</span>
          <button onClick={(e) => { e.stopPropagation(); dismissToast(t.id); }} aria-label="Close">×</button>
        </div>
      ))}
    </div>
  );
}
