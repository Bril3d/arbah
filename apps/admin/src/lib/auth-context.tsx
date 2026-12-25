import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { adminApi } from './admin-api';
import { clearMemoryCsrf, primeCsrfToken, setUnauthenticatedHandler } from './api-client';
import type { User } from './types';

interface AuthContextValue {
  user: User | null;
  isLoading: boolean;
  isSigningOut: boolean;
  sessionExpired: boolean;
  wasManualSignOut: () => boolean;
  clearManualSignOut: () => void;
  login: (email: string, password: string) => Promise<User>;
  register: (email: string, name: string, password: string) => Promise<User>;
  logout: () => Promise<void>;
  clearSessionExpired: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const qc = useQueryClient();
  const [sessionExpired, setSessionExpired] = useState(false);
  const [isSigningOut, setIsSigningOut] = useState(false);
  const manualSignOutRef = useRef(false);

  const meQuery = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: async () => {
      const res = await adminApi.session();
      return res.authenticated ? res.user : null;
    },
    staleTime: 60_000,
    retry: false,
  });

  useEffect(() => {
    setUnauthenticatedHandler(() => {
      clearMemoryCsrf();
      manualSignOutRef.current = false;
      qc.setQueryData(['auth', 'me'], null);
      qc.removeQueries({
        predicate: (q) => !(q.queryKey[0] === 'auth' && q.queryKey[1] === 'me'),
      });
      setSessionExpired(true);
    });
    return () => setUnauthenticatedHandler(null);
  }, [qc]);

  const login = useCallback(
    async (email: string, password: string) => {
      const res = await adminApi.login({ email, password });
      primeCsrfToken(res.csrf_token);
      manualSignOutRef.current = false;
      setSessionExpired(false);
      await qc.cancelQueries({
        predicate: (q) => !(q.queryKey[0] === 'auth' && q.queryKey[1] === 'me'),
      });
      qc.removeQueries({
        predicate: (q) => !(q.queryKey[0] === 'auth' && q.queryKey[1] === 'me'),
      });
      qc.setQueryData(['auth', 'me'], res.user);
      return res.user;
    },
    [qc],
  );

  const register = useCallback(async (email: string, name: string, password: string) => {
    const res = await adminApi.register({ email, name, password });
    return res.user;
  }, []);

  const logout = useCallback(async () => {
    setIsSigningOut(true);
    manualSignOutRef.current = true;
    try {
      await adminApi.logout();
    } catch {
      // Even if the session was already revoked/expired or unreachable, clear local state immediately.
    } finally {
      clearMemoryCsrf();
      setSessionExpired(false);
      await qc.cancelQueries();
      qc.setQueryData(['auth', 'me'], null);
      qc.removeQueries({
        predicate: (q) => !(q.queryKey[0] === 'auth' && q.queryKey[1] === 'me'),
      });
      setIsSigningOut(false);
    }
  }, [qc]);

  const clearSessionExpired = useCallback(() => setSessionExpired(false), []);
  const wasManualSignOut = useCallback(() => manualSignOutRef.current, []);
  const clearManualSignOut = useCallback(() => {
    manualSignOutRef.current = false;
  }, []);

  return (
    <AuthContext.Provider
      value={{
        user: meQuery.data ?? null,
        isLoading: meQuery.isLoading,
        isSigningOut,
        sessionExpired,
        wasManualSignOut,
        clearManualSignOut,
        login,
        register,
        logout,
        clearSessionExpired,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used inside AuthProvider');
  }
  return ctx;
}
