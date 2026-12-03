import { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { api } from '../api';
import { emit, close as closeSocket, connect as connectSocket } from '../socket';

const AppContext = createContext(null);

export function AppProvider({ children }) {
    const [user, setUser] = useState(null);
  const [balance, setBalance] = useState(0);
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

    useEffect(() => {
    let active = true;
    api.get('/auth/me')
      .then((data) => {
        if (!active) return;
        setUser(data.user);
        setBalance(data.balance);
      })
      .catch(() => {
        if (!active) return;
        setUser(null);
        setBalance(0);
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => { active = false; };
  }, []);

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
    setUser(data.user);
    setBalance(data.balance);
    closeSocket();
    setTimeout(() => connectSocket(), 50);
    toast(`Welcome back, ${data.user.username}!`, 'success');
    return data;
  }, [toast]);

  const register = useCallback(async (payload) => {
    const data = await api.post('/auth/register', payload);
    setUser(data.user);
    setBalance(data.balance);
    closeSocket();
    setTimeout(() => connectSocket(), 50);
    toast('Account created. KSh 500 welcome bonus credited!', 'success');
    return data;
  }, [toast]);

  const logout = useCallback(async () => {
    try {
      await api.post('/auth/logout');
    } catch (_) {
      // still log out locally
    }
    setUser(null);
    setBalance(0);
    closeSocket();
    toast('You have been logged out.', 'info');
    setTimeout(() => { window.location.replace('/'); }, 50);
  }, [toast]);

    const value = {
    user,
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
        isAuthenticated: Boolean(user),
  };

  return <AppContext.Provider value={value}>{children}</AppContext.Provider>;
}

export function useApp() {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error('useApp must be used inside AppProvider');
  return ctx;
}
