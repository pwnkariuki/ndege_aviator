import { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { api, getToken, onTokenChange, setToken } from '../api';
import { emit, close as closeSocket } from '../socket';

const AppContext = createContext(null);

export function AppProvider({ children }) {
  const [user, setUser] = useState(null);
  const [balance, setBalance] = useState(0);
  const [token, setLocalToken] = useState(getToken());
  const [loading, setLoading] = useState(true);
  const [toasts, setToasts] = useState([]);

  const toast = useCallback((message, type = 'info') => {
    const id = `${Date.now()}-${Math.random()}`;
    setToasts((prev) => [...prev, { id, message, type }]);
    setTimeout(() => setToasts((prev) => prev.filter((t) => t.id !== id)), 4500);
  }, []);

  const dismissToast = useCallback((id) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  useEffect(() => onTokenChange((next) => setLocalToken(next)), []);

  useEffect(() => {
    let active = true;
    if (!getToken()) {
      setLoading(false);
      return () => { active = false; };
    }
    api.get('/auth/me')
      .then((data) => {
        if (!active) return;
        setUser(data.user);
        setBalance(data.balance);
      })
      .catch(() => {
        if (!active) return;
        setToken(null);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (token) emit('auth', token);
  }, [token, user]);

  const refreshBalance = useCallback(async () => {
    try {
      const data = await api.get('/auth/me');
      setUser(data.user);
      setBalance(data.balance);
      return data.balance;
    } catch (err) {
      toast(err.message, 'error');
      return null;
    }
  }, [toast]);

  const login = useCallback(async (identifier, password) => {
    const data = await api.post('/auth/login', { identifier, password });
    setToken(data.token);
    setUser(data.user);
    setBalance(data.balance);
    emit('auth', data.token);
    toast(`Welcome back, ${data.user.username}!`, 'success');
    return data;
  }, [toast]);

  const register = useCallback(async (payload) => {
    const data = await api.post('/auth/register', payload);
    setToken(data.token);
    setUser(data.user);
    setBalance(data.balance);
    emit('auth', data.token);
    toast('Account created. KSh 500 welcome bonus credited!', 'success');
    return data;
  }, [toast]);

  const logout = useCallback(async () => {
    try {
      await api.post('/auth/logout');
    } catch (_) {
      // still log out locally
    }
    setToken(null);
    setUser(null);
    setBalance(0);
    closeSocket();
    toast('You have been logged out.', 'info');
  }, [toast]);

  const value = {
    user,
    token,
    balance,
    loading,
    toasts,
    toast,
    dismissToast,
    login,
    register,
    logout,
    refreshBalance,
    setBalance,
    isAuthenticated: Boolean(token && user),
  };

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

export function useApp() {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used inside AppProvider');
  return ctx;
}
