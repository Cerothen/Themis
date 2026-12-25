import { useMutation, useQuery } from '@tanstack/react-query';
import { api, unwrap } from './client';
import { ApiError } from './errors';
import { held, setPerson } from './http';

export function useMe() {
  return useQuery({
    queryKey: ['me'],
    queryFn: async () => {
      try {
        const me = await unwrap(api.GET('/api/v1/me'));
        setPerson(me);
        return me;
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) {
          setPerson(null);
          return null;
        }
        throw e;
      }
    },
    retry: false,
    staleTime: 30_000,
  });
}

export const useAuthConfig = () => useQuery({ queryKey: ['auth-config'], queryFn: () => unwrap(api.GET('/api/v1/auth/config')) });

export const useRegistry = () =>
  useQuery({ queryKey: ['registry'], queryFn: () => unwrap(api.GET('/api/v1/settings/registry')), staleTime: Infinity });

export const usePermissions = () =>
  useQuery({ queryKey: ['permissions'], queryFn: () => unwrap(api.GET('/api/v1/permissions')), staleTime: Infinity });

/**
 * Whether the person holds a permission; without one, anybody signed in does, and 'admin' stands
 * for being an administrator. A permission about children or devices can be held for some of them
 * only: give the `id` of the one it is about, or leave it out to ask for any.
 */
export function useCan() {
  const me = useMe().data;
  return (perm?: string, id?: string | null) => {
    if (!perm) return true;
    if (perm === 'admin') return !!me?.isAdmin;
    return !!me && !!held(me, id)?.includes(perm);
  };
}

export function useLogout() {
  return useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/auth/logout')),
    // A fresh page: nothing of the person who left stays in memory.
    onSuccess: (r) => location.assign((r as { redirect?: string } | undefined)?.redirect || '/login'),
  });
}

export const useCapabilities = () =>
  useQuery({ queryKey: ['capabilities'], queryFn: () => unwrap(api.GET('/api/v1/capabilities')), staleTime: Infinity });
