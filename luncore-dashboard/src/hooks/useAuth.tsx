import { createContext, useContext, useState, useCallback, type ReactNode } from 'react';
import * as api from '../lib/api';

interface AuthState {
  isAuthenticated: boolean;
  role: string | null;
  signIn: (clientId: string, clientSecret: string) => Promise<void>;
  signOut: () => void;
}

const AuthContext = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [isAuthenticated, setIsAuthenticated] = useState<boolean>(!!api.getToken());
  const [role, setRole] = useState<string | null>(localStorage.getItem('luncore_role'));

  const signIn = useCallback(async (clientId: string, clientSecret: string) => {
    const res = await api.login(clientId, clientSecret);
    api.setToken(res.access_token);
    localStorage.setItem('luncore_role', res.role);
    setRole(res.role);
    setIsAuthenticated(true);
  }, []);

  const signOut = useCallback(() => {
    api.clearToken();
    localStorage.removeItem('luncore_role');
    setRole(null);
    setIsAuthenticated(false);
  }, []);

  return (
    <AuthContext.Provider value={{ isAuthenticated, role, signIn, signOut }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used within AuthProvider');
  return ctx;
}
