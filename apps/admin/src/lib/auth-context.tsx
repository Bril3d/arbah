import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { adminApi } from './admin-api';
import { ApiError, clearMemoryCsrf, primeCsrfToken, setUnauthenticatedHandler } from './api-client';
import type { User } from './types';

interface AuthContextValue {
  user: User | null;
  isLoading: boolean;
  sessionExpired: boolean;
  login: (email: string, password: string) => Promise<User>;
  register: (email: string, name: string, password: string) => Promise<User>;
  logout: () => Promise<void>;
  clearSessionExpired: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const qc = useQueryClient();
  const [sessionExpired, setSessionExpired] = useState(false);

  const meQuery = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: async () => {
      try {
        const res = await adminApi.me();
        return res.user;
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          return null;
        }
        throw err;
      }
    },
    staleTime: 60_000,
    retry: false,
  });

  useEffect(() => {
    setUnauthenticatedHandler(() => {
      clearMemoryCsrf();
      qc.setQueryData(['auth', 'me'], null);
      setSessionExpired(true);
    });
    return () => setUnauthenticatedHandler(null);
  }, [qc]);

  const login = useCallback(
    async (email: string, password: string) => {
      const res = await adminApi.login({ email, password });
      primeCsrfToken(res.csrf_token);
      setSessionExpired(false);
      qc.setQueryData(['auth', 'me'], res.user);
      await qc.invalidateQueries({ queryKey: ['store'] });
      return res.user;
    },
    [qc],
  );

  const register = useCallback(async (email: string, name: string, password: string) => {
    const res = await adminApi.register({ email, name, password });
    return res.user;
  }, []);

  const logout = useCallback(async () => {
    try {
      await adminApi.logout();
    } finally {
      clearMemoryCsrf();
      setSessionExpired(false);
      qc.clear();
      qc.setQueryData(['auth', 'me'], null);
    }
  }, [qc]);

  const clearSessionExpired = useCallback(() => setSessionExpired(false), []);

  return (
    <AuthContext.Provider
      value={{
        user: meQuery.data ?? null,
        isLoading: meQuery.isLoading,
        sessionExpired,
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
