import { useQuery } from '@tanstack/react-query';
import { api, ApiError, unwrap } from './client';

export function useMe() {
  return useQuery({
    queryKey: ['me'],
    queryFn: async () => {
      try {
        return await unwrap(api.GET('/api/v1/me'));
      } catch (e) {
        if (e instanceof ApiError && e.status === 401) return null;
        throw e;
      }
    },
    retry: false,
  });
}

export const useSetupStatus = () => useQuery({ queryKey: ['setup'], queryFn: () => unwrap(api.GET('/api/v1/system/setup')) });

export const useProviders = () => useQuery({ queryKey: ['providers'], queryFn: () => unwrap(api.GET('/api/v1/auth/providers')) });

export const useVersion = () => useQuery({ queryKey: ['version'], queryFn: () => unwrap(api.GET('/api/v1/system/version')), staleTime: 60_000 });

export const useCapabilities = () =>
  useQuery({
    queryKey: ['capabilities'],
    queryFn: () => unwrap(api.GET('/api/v1/system/capabilities')),
    staleTime: Infinity,
  });

export const useGuardians = () => useQuery({ queryKey: ['guardians'], queryFn: () => unwrap(api.GET('/api/v1/guardians')) });

export const useDevices = () => useQuery({ queryKey: ['devices'], queryFn: () => unwrap(api.GET('/api/v1/devices')), refetchInterval: 60_000 });

export const useDevice = (id: string | null) =>
  useQuery({
    queryKey: ['devices', id],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}', { params: { path: { id: id! } } })),
    enabled: !!id,
  });

export const useChildren = () => useQuery({ queryKey: ['children'], queryFn: () => unwrap(api.GET('/api/v1/children')) });

export const useAppGroups = () => useQuery({ queryKey: ['app-groups'], queryFn: () => unwrap(api.GET('/api/v1/app-groups')) });

export const useSchedules = (childId: string | null) =>
  useQuery({
    queryKey: ['schedules', childId],
    queryFn: () => unwrap(api.GET('/api/v1/children/{id}/schedules', { params: { path: { id: childId! } } })),
    enabled: !!childId,
  });

export const useAllSchedules = () => useQuery({ queryKey: ['schedules', 'all'], queryFn: () => unwrap(api.GET('/api/v1/schedules')) });

export const useAppCatalog = () => useQuery({ queryKey: ['apps'], queryFn: () => unwrap(api.GET('/api/v1/apps')), staleTime: 60_000 });

export const useAppRelease = () =>
  useQuery({ queryKey: ['app-release'], queryFn: () => unwrap(api.GET('/api/v1/downloads/apk')), staleTime: 60_000 });
