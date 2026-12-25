import { useMutation, useQuery } from '@tanstack/react-query';
import { api, unwrap } from './client';
import { ApiError } from './errors';
import { setPerson } from './http';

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

/** True if the signed-in user holds `perm` (empty perm: any signed-in user). */
/** Whether the person holds a permission; 'admin' stands for being an administrator. */
export function useCan() {
  const me = useMe();
  return (perm?: string) => !perm || (perm === 'admin' && !!me.data?.isAdmin) || !!me.data?.permissions?.includes(perm);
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
